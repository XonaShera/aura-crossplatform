//go:build windows

package updater

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"
)

func Supported() bool { return true }

// Install downloads the release executable and launches a detached PowerShell
// helper that waits for Aura to exit, replaces the running exe and restarts it.
func Install(ctx context.Context, client *http.Client, rel Release, progress func(done, total int64)) error {
	if rel.Asset.URL == "" {
		return ErrNoAsset
	}
	exePath, err := os.Executable()
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	dir, err := os.MkdirTemp("", "aura-update-*")
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(dir)
		}
	}()
	newPath := filepath.Join(dir, "aura-update.exe")
	if err := DownloadAsset(ctx, client, rel.Asset, newPath, progress); err != nil {
		return err
	}
	scriptPath := filepath.Join(dir, "install-update.ps1")
	script := buildInstallScript(exePath, newPath, dir, os.Getpid())
	if err := os.WriteFile(scriptPath, []byte(script), 0o600); err != nil {
		return err
	}
	if err := launchUpdateHelper(scriptPath, filepath.Dir(exePath)); err != nil {
		return err
	}
	ok = true
	return nil
}

func buildInstallScript(exePath, newPath, tempDir string, pid int) string {
	q := func(s string) string {
		return strings.ReplaceAll(s, "'", "''")
	}
	return fmt.Sprintf(`$ErrorActionPreference = 'SilentlyContinue'
Wait-Process -Id %d -ErrorAction SilentlyContinue
$done = $false
for ($i = 0; $i -lt 120; $i++) {
    try {
        if (Test-Path -LiteralPath '%s') {
            Remove-Item -LiteralPath '%s' -Force -ErrorAction Stop
        }
        Move-Item -LiteralPath '%s' -Destination '%s' -Force -ErrorAction Stop
        $done = $true
        break
    } catch {
        Start-Sleep -Milliseconds 500
    }
}
if ($done) {
    Start-Process -FilePath '%s' -WorkingDirectory '%s'
}
Remove-Item -LiteralPath '%s' -Recurse -Force -ErrorAction SilentlyContinue
`, pid, q(exePath), q(exePath), q(newPath), q(exePath), q(exePath), q(filepath.Dir(exePath)), q(tempDir))
}

func encodePowerShell(script string) string {
	units := utf16.Encode([]rune(script))
	b := make([]byte, len(units)*2)
	for i, u := range units {
		b[i*2] = byte(u)
		b[i*2+1] = byte(u >> 8)
	}
	return base64.StdEncoding.EncodeToString(b)
}

func launchUpdateHelper(scriptPath, workDir string) error {
	systemRoot := os.Getenv("SystemRoot")
	if systemRoot == "" {
		systemRoot = `C:\Windows`
	}
	ps := filepath.Join(systemRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	if _, err := os.Stat(ps); err != nil {
		ps = "powershell.exe"
	}
	script, err := os.ReadFile(scriptPath)
	if err != nil {
		return err
	}
	cmd := exec.Command(ps, "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-EncodedCommand", encodePowerShell(string(script)))
	cmd.Dir = workDir
	// CREATE_NO_WINDOW
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := cmd.Start(); err != nil {
		return err
	}
	if err := cmd.Process.Release(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return err
	}
	return nil
}

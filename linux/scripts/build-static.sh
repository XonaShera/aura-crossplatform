#!/usr/bin/env bash
# Builds a single-file self-contained Linux binary for Aura.
#
# The outer launcher is a genuinely static Go executable (CGO_ENABLED=0).
# It embeds a compressed runtime bundle (the Aura binary built with the
# static-friendly pure-Go audio backend, GL/X11/Wayland/ALSA shared libraries
# and the glibc loader), extracts it into the user's cache on first launch and
# executes it with the bundled loader. This removes the need to install
# GStreamer, X11/Wayland development packages or ALSA development packages on
# the target machine; only the system GPU driver (Mesa/EGL) and audio server
# remain external, which is unavoidable for any OpenGL Linux application.
set -euo pipefail

cd "$(dirname "$0")/.."
OUT_DIR="$(pwd)/bin"
OUT="${1:-$OUT_DIR/aura}"
mkdir -p "$OUT_DIR"
OUT="$(cd "$(dirname "$OUT")" && pwd)/$(basename "$OUT")"

TMP="$(mktemp -d)"
cleanup() { rm -rf "$TMP"; }
trap cleanup EXIT

ROOT="$TMP/root"
mkdir -p "$ROOT/libexec" "$ROOT/lib"

echo "==> building inner Aura binary (pure-Go MP3 + ALSA backend)" >&2
GOOS=linux GOARCH=amd64 CGO_ENABLED=1 go build -tags aura_static -trimpath -o "$ROOT/libexec/aura" ./cmd/aura

INNER="$ROOT/libexec/aura"

echo "==> collecting runtime libraries" >&2
INTERP="$(readelf -l "$INNER" | sed -n 's@.*Requesting program interpreter: \(.*\)\]@\1@p' | head -n1)"
if [ -z "$INTERP" ] || [ ! -e "$INTERP" ]; then
  for p in /lib64/ld-linux-x86-64.so.2 /lib/x86_64-linux-gnu/ld-linux-x86-64.so.2 /usr/lib64/ld-linux-x86-64.so.2; do
    if [ -e "$p" ]; then INTERP="$p"; break; fi
  done
fi
if [ -z "${INTERP:-}" ] || [ ! -e "$INTERP" ]; then
  echo "error: could not find the dynamic loader" >&2
  exit 1
fi
cp -L "$INTERP" "$ROOT/lib/ld-linux-x86-64.so.2"

while read -r name path; do
  [ -n "${name:-}" ] || continue
  case "$name" in */*) continue ;; esac
  [ -n "${path:-}" ] || continue
  [ -e "$path" ] || continue
  cp -L "$path" "$ROOT/lib/$name"
done < <(ldd "$INNER" | awk '/=> \// {print $1, $3}')

# Libraries opened at runtime by name (Gio's GL loader).
copy_runtime_lib() {
  local name="$1" path=""
  if command -v ldconfig >/dev/null 2>&1; then
    path="$(ldconfig -p 2>/dev/null | awk -v n="$name" '$1 == n {print $NF; exit}')"
  fi
  if [ -z "$path" ] || [ ! -e "$path" ]; then
    for d in /usr/lib /usr/lib64 /usr/lib/x86_64-linux-gnu /lib /lib64 /lib/x86_64-linux-gnu; do
      if [ -e "$d/$name" ]; then path="$d/$name"; break; fi
    done
  fi
  if [ -n "$path" ] && [ -e "$path" ]; then
    cp -L "$path" "$ROOT/lib/$name"
  fi
}
copy_runtime_lib libGLESv2.so.2
copy_runtime_lib libGLESv2.so.3.0
# Keep libglvnd's client libs, but not the Mesa vendor driver: the latter must
# match the target machine's kernel/GPU stack and is loaded from the system.
rm -f "$ROOT/lib/libEGL_mesa.so.0" "$ROOT/lib/libgallium"*.so*

echo "==> packing payload" >&2
tar -C "$ROOT" -czf "$TMP/payload.tar.gz" .

echo "==> building static launcher" >&2
cp "$TMP/payload.tar.gz" "$TMP/payload.tar.gz.embed"
cat > "$TMP/main.go" <<'GOEOF'
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

//go:embed payload.tar.gz.embed
var payload []byte

func envSetDefault(key, val string) {
	if os.Getenv(key) == "" {
		_ = os.Setenv(key, val)
	}
}

func ensureGODEBUG() {
	v := os.Getenv("GODEBUG")
	if strings.Contains(v, "netdns=") {
		return
	}
	if v == "" {
		_ = os.Setenv("GODEBUG", "netdns=go")
	} else {
		_ = os.Setenv("GODEBUG", v+",netdns=go")
	}
}

func existingDirs(paths []string) []string {
	var out []string
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

func existingFile(paths []string) string {
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func extractPayload(dir string) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".aura-extract-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)

	gz, err := gzip.NewReader(bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("payload: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("payload: %w", err)
		}
		name := filepath.Clean(hdr.Name)
		if name == "." || name == "" || strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			continue
		}
		target := filepath.Join(tmp, name)
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			mode := os.FileMode(hdr.Mode) & 0o777
			if mode == 0 {
				mode = 0o644
			}
			f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(f, tr)
			closeErr := f.Close()
			if copyErr != nil {
				return copyErr
			}
			if closeErr != nil {
				return closeErr
			}
			_ = os.Chmod(target, mode)
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			_ = os.Symlink(hdr.Linkname, target)
		}
	}
	if err := os.WriteFile(filepath.Join(tmp, ".ready"), []byte("ok"), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, dir); err != nil {
		if _, statErr := os.Stat(filepath.Join(dir, ".ready")); statErr == nil {
			return nil
		}
		return err
	}
	return nil
}

func main() {
	sum := sha256.Sum256(payload)
	id := hex.EncodeToString(sum[:10])
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = filepath.Join(os.TempDir(), fmt.Sprintf("aura-%d", os.Getuid()))
	}
	dir := filepath.Join(base, "aura-static", id)
	if _, err := os.Stat(filepath.Join(dir, ".ready")); err != nil {
		if err := extractPayload(dir); err != nil {
			// Read-only home/cache: fall back to a temporary extraction.
			dir, err = os.MkdirTemp("", "aura-static-")
			if err != nil {
				fmt.Fprintln(os.Stderr, "aura:", err)
				os.Exit(1)
			}
			if err := extractPayload(dir); err != nil {
				fmt.Fprintln(os.Stderr, "aura:", err)
				os.Exit(1)
			}
		}
	}

	loader := filepath.Join(dir, "lib", "ld-linux-x86-64.so.2")
	inner := filepath.Join(dir, "libexec", "aura")
	ensureGODEBUG()

	var vendorDirs []string
	if v := os.Getenv("__EGL_VENDOR_LIBRARY_DIRS"); v != "" {
		vendorDirs = strings.Split(v, ":")
	} else {
		vendorDirs = existingDirs([]string{
			"/run/opengl-driver/share/glvnd/egl_vendor.d",
			"/usr/share/glvnd/egl_vendor.d",
			"/etc/glvnd/egl_vendor.d",
		})
		if len(vendorDirs) > 0 {
			_ = os.Setenv("__EGL_VENDOR_LIBRARY_DIRS", strings.Join(vendorDirs, ":"))
		}
	}

	if p := existingFile([]string{"/etc/alsa/alsa.conf", "/usr/share/alsa/alsa.conf"}); p != "" {
		envSetDefault("ALSA_CONFIG_PATH", p)
	}
	if p := existingFile([]string{"/usr/share/X11/locale/en_US.UTF-8/Compose", "/usr/share/X11/locale"}); p != "" {
		if strings.HasSuffix(p, "/Compose") {
			p = filepath.Dir(filepath.Dir(p))
		}
		envSetDefault("XLOCALEDIR", p)
	}
	if dirs := existingDirs([]string{"/usr/share/X11/xkb", "/etc/X11/xkb"}); len(dirs) > 0 {
		envSetDefault("XKB_CONFIG_ROOT", dirs[0])
	}

	libDirs := []string{filepath.Join(dir, "lib")}
	libDirs = append(libDirs, existingDirs([]string{
		"/run/opengl-driver/lib",
		"/run/current-system/sw/lib",
		"/usr/lib/x86_64-linux-gnu",
		"/usr/lib64",
		"/usr/lib",
		"/lib/x86_64-linux-gnu",
		"/lib64",
		"/lib",
	})...)
	if extra := os.Getenv("LD_LIBRARY_PATH"); extra != "" {
		libDirs = append(libDirs, strings.Split(extra, ":")...)
	}

	args := append([]string{"aura", "--argv0", "aura", "--library-path", strings.Join(libDirs, ":"), inner}, os.Args[1:]...)
	if err := syscall.Exec(loader, args, os.Environ()); err != nil {
		fmt.Fprintln(os.Stderr, "aura:", err)
		os.Exit(1)
	}
}
GOEOF
(
  cd "$TMP"
  cat > go.mod <<'MODEOF'
module aura-static-launcher

go 1.24
MODEOF
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o "$OUT" .
)
chmod 755 "$OUT"
echo "==> built $OUT" >&2
ls -lh "$OUT" >&2
file "$OUT" >&2

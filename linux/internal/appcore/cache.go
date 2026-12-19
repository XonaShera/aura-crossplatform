package appcore

import (
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/config"
)

func directorySize(root string) int64 {
	if root == "" {
		return 0
	}
	var total int64
	_ = filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry == nil {
			return nil
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total
}

func (a *App) cacheBytesLocked() int64 {
	now := time.Now()
	if !a.cacheBytesAt.IsZero() && now.Sub(a.cacheBytesAt) < 2*time.Second {
		return a.cacheBytes
	}
	a.cacheBytes = directorySize(a.Paths.CacheDir)
	a.cacheBytesAt = now
	return a.cacheBytes
}

func (a *App) CacheSizeBytes() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cacheBytes = directorySize(a.Paths.CacheDir)
	a.cacheBytesAt = time.Now()
	return a.cacheBytes
}

func (a *App) SetCacheSettings(enabled bool, maxSizeMB int) {
	maxSizeMB = normalizeCacheMaxSizeMB(maxSizeMB)
	_ = a.Cfg.Update(func(c *config.Config) {
		c.CacheEnabled = enabled
		c.CacheMaxSizeMB = maxSizeMB
	})
	a.mu.Lock()
	if a.client != nil {
		a.Controller.applyClientOptions(a.client)
	}
	a.mu.Unlock()
}

// ClearCache removes cached API responses, covers and lyrics while keeping the
// cache directory itself and never touching downloads, data or configuration.
func (a *App) ClearCache() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	root := a.Paths.CacheDir
	if root == "" {
		a.cacheBytes = 0
		a.cacheBytesAt = time.Now()
		a.setNoteLocked("Cache cleared.")
		return 0
	}
	entries, err := os.ReadDir(root)
	var freed int64
	if err == nil {
		for _, entry := range entries {
			path := filepath.Join(root, entry.Name())
			size := int64(0)
			if entry.IsDir() {
				size = directorySize(path)
			} else if info, infoErr := entry.Info(); infoErr == nil && info.Mode().IsRegular() {
				size = info.Size()
			}
			if removeErr := os.RemoveAll(path); removeErr == nil {
				freed += size
			}
		}
	}
	_ = os.MkdirAll(root, 0o700)
	a.cacheBytes = 0
	a.cacheBytesAt = time.Now()
	a.setNoteLocked("Cache cleared.")
	return freed
}

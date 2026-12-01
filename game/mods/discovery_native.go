//go:build !js

package mods

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var modsDirConfig struct {
	sync.RWMutex
	path string
}

// SetModsDir configures a custom directory for external mods. Passing an empty
// path restores the default (~/.s30/mods).
func SetModsDir(dir string) {
	modsDirConfig.Lock()
	defer modsDirConfig.Unlock()
	modsDirConfig.path = dir
}

// ModsDir returns the directory scanned for external .zip and folder mods.
func ModsDir() (string, error) {
	modsDirConfig.RLock()
	configured := modsDirConfig.path
	modsDirConfig.RUnlock()
	if configured != "" {
		return configured, nil
	}
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(homeDir, ".s30", "mods"), nil
}

// LoadFromPath loads a mod from a .zip file or unpacked directory path.
func LoadFromPath(p string) (*Mod, error) {
	info, err := os.Stat(p)
	if err != nil {
		return nil, fmt.Errorf("stat mod path %q: %w", p, err)
	}
	if info.IsDir() {
		m := loadDirMod(p)
		if m.Err != nil {
			return nil, m.Err
		}
		return m, nil
	}
	if strings.EqualFold(filepath.Ext(p), ".zip") {
		m := loadZipMod(p)
		if m.Err != nil {
			return nil, m.Err
		}
		return m, nil
	}
	return nil, fmt.Errorf("unsupported mod path %q (expected .zip file or directory)", p)
}

func tryLoadPath(idOrPath string) (*Mod, bool, error) {
	if _, err := os.Stat(idOrPath); err != nil {
		return nil, false, nil
	}
	m, err := LoadFromPath(idOrPath)
	return m, true, err
}

func discoverExternal() []*Mod {
	dir, err := ModsDir()
	if err != nil || dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fmt.Printf("mods: failed to read %s: %v\n", dir, err)
		}
		return nil
	}

	var out []*Mod
	for _, entry := range entries {
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		fullPath := filepath.Join(dir, name)
		if entry.IsDir() {
			out = append(out, loadDirMod(fullPath))
			continue
		}
		if strings.EqualFold(filepath.Ext(name), ".zip") {
			out = append(out, loadZipMod(fullPath))
		}
	}
	return out
}

func loadDirMod(dir string) *Mod {
	fsys := filteredModFS{base: os.DirFS(dir)}
	return inspectModFS(fsys, SourceDir, dir, func() (fs.FS, io.Closer, error) {
		return filteredModFS{base: os.DirFS(dir)}, nil, nil
	})
}

func loadZipMod(zipPath string) *Mod {
	fsys, closer, err := openZipModFS(zipPath)
	if err != nil {
		return &Mod{
			Source:   SourceZip,
			Location: zipPath,
			Err:      err,
		}
	}
	defer closer.Close()
	return inspectModFS(fsys, SourceZip, zipPath, func() (fs.FS, io.Closer, error) {
		return openZipModFS(zipPath)
	})
}

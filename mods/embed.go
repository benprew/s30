package mods

import (
	"embed"
	"io/fs"
	"sync"
)

// EmbeddedFS contains all built-in mods shipped inside the binary.
//
//go:embed all:*
var EmbeddedFS embed.FS

var (
	registeredMu sync.RWMutex
	registered   = map[string]fs.FS{}
)

// RegisterBuiltIn registers an additional embedded mod filesystem under id.
// Build-tagged files can call this in init() for platform-specific built-in mods.
func RegisterBuiltIn(id string, fsys fs.FS) {
	if id == "" || fsys == nil {
		return
	}
	registeredMu.Lock()
	defer registeredMu.Unlock()
	registered[id] = fsys
}

// RegisteredBuiltIns returns a shallow copy of build-tag-registered built-in mods.
func RegisteredBuiltIns() map[string]fs.FS {
	registeredMu.RLock()
	defer registeredMu.RUnlock()
	out := make(map[string]fs.FS, len(registered))
	for k, v := range registered {
		out[k] = v
	}
	return out
}

//go:build js

package mods

import "fmt"

// SetModsDir is a no-op on WebAssembly where only built-in mods are supported.
func SetModsDir(string) {}

// ModsDir returns an empty path on WebAssembly.
func ModsDir() (string, error) {
	return "", nil
}

// LoadFromPath is unsupported on WebAssembly in v1.
func LoadFromPath(p string) (*Mod, error) {
	return nil, fmt.Errorf("loading external mod path %q is not supported on web", p)
}

func tryLoadPath(string) (*Mod, bool, error) {
	return nil, false, nil
}

func discoverExternal() []*Mod {
	return nil
}

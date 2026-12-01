package mods

import (
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"

	embeddedmods "github.com/benprew/s30/mods"
)

// Discover returns all built-in and platform-discovered mods, sorted by display
// name. Invalid mods are included with Err set rather than failing discovery.
func Discover() ([]*Mod, error) {
	builtIn := discoverBuiltIn()
	external := discoverExternal()
	return mergeDiscoveredMods(builtIn, external), nil
}

// FindByID finds a valid discovered mod by its manifest ID.
func FindByID(id string) (*Mod, error) {
	all, err := Discover()
	if err != nil {
		return nil, err
	}
	for _, m := range all {
		if m.Valid() && m.Manifest.ID == id {
			return m, nil
		}
	}
	return nil, fmt.Errorf("mod %q not found", id)
}

// Resolve locates a mod by filesystem path (on platforms that support external
// mods) or by discovered manifest ID.
func Resolve(idOrPath string) (*Mod, error) {
	idOrPath = strings.TrimSpace(idOrPath)
	if idOrPath == "" {
		return nil, fmt.Errorf("mod identifier is empty")
	}
	if m, ok, err := tryLoadPath(idOrPath); ok {
		return m, err
	}
	return FindByID(idOrPath)
}

func discoverBuiltIn() []*Mod {
	found := discoverBuiltInFromFS(embeddedmods.EmbeddedFS)
	for id, fsys := range embeddedmods.RegisteredBuiltIns() {
		found = append(found, inspectModFS(fsys, SourceBuiltIn, "embedded:"+id, func() (fs.FS, io.Closer, error) {
			return fsys, nil, nil
		}))
	}
	return found
}

func discoverBuiltInFromFS(root fs.FS) []*Mod {
	entries, err := fs.ReadDir(root, ".")
	if err != nil {
		return nil
	}
	var out []*Mod
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dirName := entry.Name()
		sub, err := fs.Sub(root, dirName)
		if err != nil {
			continue
		}
		if _, statErr := fs.Stat(sub, manifestFilename); statErr != nil {
			continue
		}
		modSub := sub
		out = append(out, inspectModFS(modSub, SourceBuiltIn, "embedded:"+dirName, func() (fs.FS, io.Closer, error) {
			return modSub, nil, nil
		}))
	}
	return out
}

func inspectModFS(fsys fs.FS, source Source, location string, opener func() (fs.FS, io.Closer, error)) *Mod {
	data, err := fs.ReadFile(fsys, manifestFilename)
	if err != nil {
		return &Mod{
			Source:   source,
			Location: location,
			Err:      fmt.Errorf("read %s: %w", manifestFilename, err),
		}
	}
	manifest, err := ParseManifest(data)
	if err != nil {
		return &Mod{
			Source:   source,
			Location: location,
			Err:      err,
		}
	}
	return &Mod{
		Manifest: manifest,
		Source:   source,
		Location: location,
		openFS:   opener,
	}
}

func mergeDiscoveredMods(builtIn, external []*Mod) []*Mod {
	byID := make(map[string]*Mod, len(builtIn)+len(external))
	var invalid []*Mod

	for _, m := range builtIn {
		if !m.Valid() {
			invalid = append(invalid, m)
			continue
		}
		byID[m.Manifest.ID] = m
	}

	for _, m := range external {
		if !m.Valid() {
			invalid = append(invalid, m)
			continue
		}
		if prev, exists := byID[m.Manifest.ID]; exists && prev.Source == SourceBuiltIn {
			fmt.Printf("mods: local mod %q (%s) overrides built-in mod\n", m.Manifest.ID, m.Location)
		}
		byID[m.Manifest.ID] = m
	}

	out := make([]*Mod, 0, len(byID)+len(invalid))
	for _, m := range byID {
		out = append(out, m)
	}
	out = append(out, invalid...)

	sort.Slice(out, func(i, j int) bool {
		if out[i].Valid() != out[j].Valid() {
			return out[i].Valid()
		}
		ni := strings.ToLower(out[i].DisplayName())
		nj := strings.ToLower(out[j].DisplayName())
		if ni != nj {
			return ni < nj
		}
		return out[i].Location < out[j].Location
	})
	return out
}

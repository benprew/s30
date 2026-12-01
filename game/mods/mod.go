package mods

import (
	"fmt"
	"io"
	"io/fs"
)

// Source describes where a discovered mod was loaded from.
type Source int

const (
	SourceBuiltIn Source = iota
	SourceZip
	SourceDir
)

// String returns a player-facing label for the mod source.
func (s Source) String() string {
	switch s {
	case SourceBuiltIn:
		return "Built-in"
	case SourceZip:
		return "Local"
	case SourceDir:
		return "Local"
	default:
		return "Unknown"
	}
}

// Mod represents one discovered mod (valid or invalid).
type Mod struct {
	Manifest Manifest
	Source   Source
	Location string
	Err      error
	openFS   func() (fs.FS, io.Closer, error)
}

// Valid reports whether the mod's manifest and archive loaded without error.
func (m *Mod) Valid() bool {
	return m != nil && m.Err == nil
}

// DisplayName returns the manifest name, falling back to the mod location for
// broken mods whose manifest could not be parsed.
func (m *Mod) DisplayName() string {
	if m == nil {
		return "Vanilla"
	}
	if m.Manifest.Name != "" {
		return m.Manifest.Name
	}
	return m.Location
}

// OpenFS opens the mod's virtual filesystem rooted at the mod directory.
func (m *Mod) OpenFS() (fs.FS, io.Closer, error) {
	if m == nil {
		return nil, nil, fmt.Errorf("mod is nil")
	}
	if m.Err != nil {
		return nil, nil, m.Err
	}
	if m.openFS == nil {
		return nil, nil, fmt.Errorf("mod %q has no filesystem opener", m.Manifest.ID)
	}
	return m.openFS()
}

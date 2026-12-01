package mods

import (
	"fmt"
	"io/fs"
	"regexp"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/benprew/s30/game/domain"
)

const manifestFilename = "mod.toml"

var validModID = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// Manifest describes a mod's metadata, overlay rules, and card pool filters.
type Manifest struct {
	ID             string           `toml:"id"`
	Name           string           `toml:"name"`
	Version        string           `toml:"version"`
	Author         string           `toml:"author"`
	Description    string           `toml:"description"`
	MinGameVersion string           `toml:"min_game_version"`
	PreviewImage   string           `toml:"preview_image"`
	Overlay        OverlayConfig    `toml:"overlay"`
	Cards          CardFilterConfig `toml:"cards"`
}

// OverlayConfig controls how a mod hides base asset files or directories.
type OverlayConfig struct {
	ReplaceDirs []string `toml:"replace_dirs"`
	RemoveFiles []string `toml:"remove_files"`
}

// CardFilterConfig configures card availability dispositions and filters.
type CardFilterConfig struct {
	IncludeSets       []string `toml:"include_sets"`
	ExcludeSets       []string `toml:"exclude_sets"`
	IncludeRarities   []string `toml:"include_rarities"`
	ExcludeRestricted bool     `toml:"exclude_restricted"`
	KeepBasicLands    *bool    `toml:"keep_basic_lands"`

	Enable          []string `toml:"enable"`
	NoSale          []string `toml:"nosale"`
	NoChoose        []string `toml:"nochoose"`
	Disable         []string `toml:"disable"`
	DungeonTreasure []string `toml:"dungeon_treasure"`
	Ban             []string `toml:"ban"`
}

// ParseManifest decodes and validates a mod.toml payload.
func ParseManifest(data []byte) (Manifest, error) {
	var m Manifest
	if _, err := toml.Decode(string(data), &m); err != nil {
		return Manifest{}, fmt.Errorf("decode %s: %w", manifestFilename, err)
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Validate checks required manifest fields and overlay path safety.
func (m Manifest) Validate() error {
	if m.ID == "" {
		return fmt.Errorf("manifest is missing required field id")
	}
	if m.ID == "vanilla" {
		return fmt.Errorf("manifest id %q is reserved", m.ID)
	}
	if !validModID.MatchString(m.ID) {
		return fmt.Errorf("manifest id %q must use lowercase letters, digits, hyphens, or underscores", m.ID)
	}
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("manifest %q is missing required field name", m.ID)
	}
	if strings.TrimSpace(m.Version) == "" {
		return fmt.Errorf("manifest %q is missing required field version", m.ID)
	}
	if m.PreviewImage != "" && !isSafeRelativePath(m.PreviewImage) {
		return fmt.Errorf("manifest %q has invalid preview_image path %q", m.ID, m.PreviewImage)
	}
	for _, dir := range m.Overlay.ReplaceDirs {
		if !isSafeRelativePath(dir) {
			return fmt.Errorf("manifest %q has invalid overlay replace_dirs path %q", m.ID, dir)
		}
	}
	for _, file := range m.Overlay.RemoveFiles {
		if !isSafeRelativePath(file) {
			return fmt.Errorf("manifest %q has invalid overlay remove_files path %q", m.ID, file)
		}
	}
	return nil
}

// ToDomainCardFilters converts manifest card rules into domain reload options.
func (m Manifest) ToDomainCardFilters() domain.CardFilterOptions {
	return domain.CardFilterOptions{
		IncludeSets:       m.Cards.IncludeSets,
		ExcludeSets:       m.Cards.ExcludeSets,
		IncludeRarities:   m.Cards.IncludeRarities,
		ExcludeRestricted: m.Cards.ExcludeRestricted,
		KeepBasicLands:    m.Cards.KeepBasicLands,
		Enable:            m.Cards.Enable,
		NoSale:            m.Cards.NoSale,
		NoChoose:          m.Cards.NoChoose,
		Disable:           m.Cards.Disable,
		DungeonTreasure:   m.Cards.DungeonTreasure,
		Ban:               m.Cards.Ban,
	}
}

func (m Manifest) replaceDirSet() map[string]bool {
	if len(m.Overlay.ReplaceDirs) == 0 {
		return nil
	}
	out := make(map[string]bool, len(m.Overlay.ReplaceDirs))
	for _, p := range m.Overlay.ReplaceDirs {
		out[p] = true
	}
	return out
}

func (m Manifest) removeFileSet() map[string]bool {
	if len(m.Overlay.RemoveFiles) == 0 {
		return nil
	}
	out := make(map[string]bool, len(m.Overlay.RemoveFiles))
	for _, p := range m.Overlay.RemoveFiles {
		out[p] = true
	}
	return out
}

func isSafeRelativePath(p string) bool {
	if p == "" || strings.Contains(p, `\`) || strings.HasPrefix(p, "/") {
		return false
	}
	p = strings.TrimSuffix(p, "/")
	if p == "" || p == "." {
		return false
	}
	return fs.ValidPath(p)
}

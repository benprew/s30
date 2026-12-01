package mods

import (
	"strings"
	"testing"
)

func TestParseManifestValid(t *testing.T) {
	raw := `
id = "pauper-93_94"
name = "Pauper 93/94"
version = "1.0.0"
author = "Ben"
description = "Commons-only Shandalar."
min_game_version = "0.8.0"
preview_image = "art/preview.png"

[overlay]
replace_dirs = ["configs/rogues"]
remove_files = ["configs/quests/quests.toml"]

[cards]
include_sets = ["leb", "arn"]
exclude_sets = ["drk"]
include_rarities = ["common"]
exclude_restricted = true
enable = ["Serra Angel"]
nosale = ["Lightning Bolt"]
nochoose = ["Dark Ritual"]
disable = ["Giant Growth"]
dungeon_treasure = ["Sol Ring"]
ban = ["Chaos Orb"]
`
	m, err := ParseManifest([]byte(raw))
	if err != nil {
		t.Fatalf("ParseManifest error: %v", err)
	}
	if m.ID != "pauper-93_94" || m.Name != "Pauper 93/94" || m.Version != "1.0.0" {
		t.Fatalf("unexpected header fields: %+v", m)
	}
	if len(m.Overlay.ReplaceDirs) != 1 || m.Overlay.ReplaceDirs[0] != "configs/rogues" {
		t.Fatalf("ReplaceDirs = %v", m.Overlay.ReplaceDirs)
	}

	opts := m.ToDomainCardFilters()
	if !opts.ExcludeRestricted || len(opts.NoSale) != 1 || len(opts.DungeonTreasure) != 1 || len(opts.Ban) != 1 {
		t.Fatalf("unexpected domain card filter options: %+v", opts)
	}
}

func TestParseManifestRejectsInvalidFields(t *testing.T) {
	cases := []struct {
		name    string
		toml    string
		wantErr string
	}{
		{
			name:    "missing id",
			toml:    `name = "X"` + "\n" + `version = "1.0.0"`,
			wantErr: "id",
		},
		{
			name:    "reserved vanilla id",
			toml:    `id = "vanilla"` + "\n" + `name = "X"` + "\n" + `version = "1.0.0"`,
			wantErr: "reserved",
		},
		{
			name:    "uppercase id",
			toml:    `id = "BadMod"` + "\n" + `name = "X"` + "\n" + `version = "1.0.0"`,
			wantErr: "id",
		},
		{
			name:    "missing name",
			toml:    `id = "good-id"` + "\n" + `version = "1.0.0"`,
			wantErr: "name",
		},
		{
			name:    "missing version",
			toml:    `id = "good-id"` + "\n" + `name = "Good"`,
			wantErr: "version",
		},
		{
			name: "path traversal in replace_dirs",
			toml: `id = "good-id"` + "\n" + `name = "Good"` + "\n" + `version = "1.0.0"` + "\n" +
				`[overlay]` + "\n" + `replace_dirs = ["../etc"]`,
			wantErr: "invalid",
		},
		{
			name: "absolute path in remove_files",
			toml: `id = "good-id"` + "\n" + `name = "Good"` + "\n" + `version = "1.0.0"` + "\n" +
				`[overlay]` + "\n" + `remove_files = ["/etc/passwd"]`,
			wantErr: "invalid",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseManifest([]byte(tc.toml))
			if err == nil || !strings.Contains(strings.ToLower(err.Error()), tc.wantErr) {
				t.Fatalf("ParseManifest err = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

package screens

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/benprew/s30/game/mods"
	"github.com/benprew/s30/game/save"
	"github.com/benprew/s30/game/ui/screenui"
)

func TestStartScreenModsListAndApply(t *testing.T) {
	dir := t.TempDir()
	mods.SetModsDir(dir)
	t.Cleanup(func() { mods.SetModsDir("") })

	goodDir := filepath.Join(dir, "good_mod")
	if err := os.MkdirAll(goodDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(goodDir, "mod.toml"), []byte(`
id = "good-mod"
name = "Good Mod"
version = "1.0.0"
author = "Tester"
description = "A test mod."
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "corrupt.zip"), []byte("not-a-zip"), 0o644); err != nil {
		t.Fatal(err)
	}

	s := NewStartScreen()
	s.enterModsMode()

	if s.mode != startModeMods {
		t.Fatalf("mode = %v, want startModeMods", s.mode)
	}
	if len(s.modItems) < 3 {
		t.Fatalf("modItems len = %d, want at least 3 (Vanilla + good + corrupt)", len(s.modItems))
	}
	if s.modItems[0].mod != nil {
		t.Fatal("first mod item must be Vanilla (nil)")
	}

	// Applying a corrupt mod sets modError without calling OnApplyMod.
	called := false
	s.OnApplyMod = func(*mods.Mod) error {
		called = true
		return nil
	}
	corruptIdx := -1
	goodIdx := -1
	for i, item := range s.modItems {
		if item.mod != nil && !item.mod.Valid() {
			corruptIdx = i
		}
		if item.mod != nil && item.mod.Valid() && item.mod.Manifest.ID == "good-mod" {
			goodIdx = i
		}
	}
	if corruptIdx < 0 || goodIdx < 0 {
		t.Fatalf("expected both corrupt (%d) and good (%d) mod entries", corruptIdx, goodIdx)
	}

	s.selectModIndex(corruptIdx)
	s.applySelectedMod()
	if called {
		t.Fatal("OnApplyMod must not be called for an invalid mod")
	}
	if s.modError == "" || s.mode != startModeMods {
		t.Fatalf("expected error in startModeMods, got err=%q mode=%v", s.modError, s.mode)
	}

	// Failing OnApplyMod stays in startModeMods and surfaces the error.
	s.OnApplyMod = func(*mods.Mod) error {
		return errors.New("validation boom")
	}
	s.selectModIndex(goodIdx)
	s.applySelectedMod()
	if s.mode != startModeMods || !strings.Contains(s.modError, "validation boom") {
		t.Fatalf("expected failed apply to stay in mods mode with error, got mode=%v err=%q", s.mode, s.modError)
	}

	// Successful OnApplyMod returns to main start menu.
	var appliedID string
	s.OnApplyMod = func(m *mods.Mod) error {
		if m != nil {
			appliedID = m.Manifest.ID
		}
		return nil
	}
	s.applySelectedMod()
	if appliedID != "good-mod" || s.mode != startModeMenu || s.modError != "" {
		t.Fatalf("apply result: id=%q mode=%v err=%q", appliedID, s.mode, s.modError)
	}
}

func TestSaveLabelsAndMissingModBlocking(t *testing.T) {
	installed := map[string]*mods.Mod{
		"pauper": {Manifest: mods.Manifest{ID: "pauper", Name: "Pauper 93/94"}},
	}
	ts := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

	vanillaLabel := formatSaveLabel(save.SaveInfo{Name: "Apprentice", SavedAt: ts}, installed)
	if strings.Contains(vanillaLabel, "[") {
		t.Fatalf("vanilla save label should not have mod badge: %q", vanillaLabel)
	}

	modLabel := formatSaveLabel(save.SaveInfo{
		Name:    "Apprentice",
		SavedAt: ts,
		Mods:    []save.ModRef{{ID: "pauper", Name: "Pauper 93/94"}},
	}, installed)
	if !strings.Contains(modLabel, "[Pauper 93/94]") {
		t.Fatalf("installed mod save label = %q, want [Pauper 93/94]", modLabel)
	}

	missingSave := save.SaveInfo{
		Name:    "Apprentice",
		SavedAt: ts,
		Mods:    []save.ModRef{{ID: "missing-mod", Name: "Jamuraa"}},
	}
	missingLabel := formatSaveLabel(missingSave, installed)
	if !strings.Contains(missingLabel, "[Missing: Jamuraa]") {
		t.Fatalf("missing mod save label = %q, want [Missing: Jamuraa]", missingLabel)
	}
	if msg := missingModMessage(missingSave, installed); !strings.Contains(msg, "missing-mod") {
		t.Fatalf("missingModMessage = %q, want missing-mod", msg)
	}

	// Verify LoadGameScreen blocks loading a save whose mod is missing.
	saveDir := t.TempDir()
	save.SetSaveDir(saveDir)
	t.Cleanup(func() { save.SetSaveDir("") })
	if err := os.WriteFile(filepath.Join(saveDir, "missing_2026-11-30_12-00-00.json"), []byte(`{
		"name": "MissingModSave",
		"game_id": "g-missing",
		"version": 4,
		"saved_at": "2026-11-30T12:00:00Z",
		"mods": [{"id": "not-installed", "name": "Not Installed"}]
	}`), 0o644); err != nil {
		t.Fatal(err)
	}

	loadScr := NewLoadGameScreen()
	if len(loadScr.saveButtons) != 1 {
		t.Fatalf("saveButtons len = %d, want 1", len(loadScr.saveButtons))
	}
	btn := loadScr.saveButtons[0]
	center := btn.Bounds.Min.Add(btn.Bounds.Size().Div(2))
	next := loadScr.handleSelection(center, true)
	if next != screenui.LoadGameScr {
		t.Fatalf("expected LoadGameScreen to stay open on missing mod, got %v", next)
	}
	if !strings.Contains(loadScr.loadError, "not-installed") {
		t.Fatalf("loadError = %q, want not-installed", loadScr.loadError)
	}
}

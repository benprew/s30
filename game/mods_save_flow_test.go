package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/mods"
	"github.com/benprew/s30/game/save"
	"github.com/benprew/s30/game/world"
)

func TestLoadSaveAutoSwitchesModsAndErrorsWhenMissing(t *testing.T) {
	saveDir := t.TempDir()
	modsDir := t.TempDir()
	save.SetSaveDir(saveDir)
	mods.SetModsDir(modsDir)
	t.Cleanup(func() {
		save.SetSaveDir("")
		mods.SetModsDir("")
		if err := mods.ActivateVanilla(mods.ActivateOptions{SkipCardImages: true}); err != nil {
			t.Fatalf("restore vanilla: %v", err)
		}
	})

	// Install a local mod in modsDir.
	modDir := filepath.Join(modsDir, "autoswitch_mod")
	if err := os.MkdirAll(filepath.Join(modDir, "text"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modDir, "mod.toml"), []byte(`
id = "autoswitch-mod"
name = "AutoSwitch Mod"
version = "1.0.0"
`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modDir, "text", "Advblocks.txt"), []byte("STARTBLOCK\nAutoSwitch Lore\nENDBLOCK\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	g, err := NewGame()
	if err != nil {
		t.Fatalf("NewGame: %v", err)
	}

	// Activate mod, build a level, and save it.
	mod, err := mods.FindByID("autoswitch-mod")
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if err = g.ActivateMod(mod); err != nil {
		t.Fatalf("ActivateMod: %v", err)
	}

	player, err := domain.NewPlayer("Tester", nil, false, domain.DifficultyEasy, domain.ColorRed)
	if err != nil {
		t.Fatalf("NewPlayer: %v", err)
	}
	modLevel, err := world.NewLevel(player)
	if err != nil {
		t.Fatalf("NewLevel: %v", err)
	}
	modLevel.SetIdentity("game-autoswitch-mod", domain.DifficultyEasy, domain.ColorRed)
	modSavePath, err := save.SaveGame(modLevel)
	if err != nil {
		t.Fatalf("SaveGame modded: %v", err)
	}

	// Switch back to Vanilla and create a vanilla save.
	if err = g.ActivateMod(nil); err != nil {
		t.Fatalf("ActivateMod(nil): %v", err)
	}
	if mods.Active() != nil {
		t.Fatal("expected Vanilla to be active")
	}
	vanillaLevel, err := world.NewLevel(player)
	if err != nil {
		t.Fatalf("NewLevel vanilla: %v", err)
	}
	vanillaLevel.SetIdentity("game-autoswitch-vanilla", domain.DifficultyEasy, domain.ColorRed)
	vanillaSavePath, err := save.SaveGame(vanillaLevel)
	if err != nil {
		t.Fatalf("SaveGame vanilla: %v", err)
	}

	// Loading the modded save from Vanilla must auto-activate autoswitch-mod.
	if err = g.loadSave(modSavePath); err != nil {
		t.Fatalf("loadSave(modSavePath): %v", err)
	}
	if mods.Active() == nil || mods.Active().Manifest.ID != "autoswitch-mod" {
		t.Fatalf("Active() = %+v, want autoswitch-mod", mods.Active())
	}
	lore, err := assets.ReadFile(assets.PathAdvblocksTXT)
	if err != nil || !strings.Contains(string(lore), "AutoSwitch Lore") {
		t.Fatalf("Advblocks.txt = %q, %v", lore, err)
	}

	// Loading the vanilla save while modded must auto-switch back to Vanilla.
	if err = g.loadSave(vanillaSavePath); err != nil {
		t.Fatalf("loadSave(vanillaSavePath): %v", err)
	}
	if mods.Active() != nil {
		t.Fatalf("Active() = %+v, want nil (Vanilla)", mods.Active())
	}

	// Loading a save whose mod is missing must fail cleanly.
	missingSavePath, err := save.SaveGameWithMods(vanillaLevel, []save.ModRef{{ID: "ghost-mod", Name: "Ghost Mod"}})
	if err != nil {
		t.Fatalf("SaveGameWithMods: %v", err)
	}
	if err = g.loadSave(missingSavePath); err == nil || !strings.Contains(err.Error(), "ghost-mod") {
		t.Fatalf("expected missing mod error for ghost-mod, got %v", err)
	}
}

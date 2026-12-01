package save

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/mods"
	"github.com/benprew/s30/game/world"
)

func TestSaveAndReadHeaderRecordsActiveMod(t *testing.T) {
	saveDir := t.TempDir()
	SetSaveDir(saveDir)
	t.Cleanup(func() {
		SetSaveDir("")
		if err := mods.ActivateVanilla(mods.ActivateOptions{SkipCardImages: true}); err != nil {
			t.Fatalf("restore vanilla: %v", err)
		}
	})

	player, err := domain.NewPlayer("Tester", nil, false, domain.DifficultyEasy, domain.ColorRed)
	if err != nil {
		t.Fatalf("NewPlayer: %v", err)
	}
	vanillaLevel := &world.Level{
		GameID:      "game-vanilla-1",
		Difficulty:  domain.DifficultyEasy,
		PlayerColor: domain.ColorRed,
		Player:      player,
	}

	vanillaPath, err := SaveGame(vanillaLevel)
	if err != nil {
		t.Fatalf("SaveGame vanilla: %v", err)
	}
	vanillaHeader, err := ReadSaveHeader(vanillaPath)
	if err != nil {
		t.Fatalf("ReadSaveHeader vanilla: %v", err)
	}
	if len(vanillaHeader.Mods) != 0 {
		t.Fatalf("vanilla save Mods = %+v, want empty", vanillaHeader.Mods)
	}

	// Activate a real mod and confirm SaveGame records it automatically.
	modDir := t.TempDir()
	if err = os.WriteFile(filepath.Join(modDir, "mod.toml"), []byte(`
id = "save-mod-test"
name = "Save Mod Test"
version = "1.2.3"
`), 0o644); err != nil {
		t.Fatal(err)
	}
	mod, err := mods.LoadFromPath(modDir)
	if err != nil {
		t.Fatalf("LoadFromPath: %v", err)
	}
	if err = mods.Activate(mod, mods.ActivateOptions{SkipCardImages: true}); err != nil {
		t.Fatalf("Activate: %v", err)
	}

	modPath, err := SaveGame(&world.Level{
		GameID:      "game-modded-1",
		Difficulty:  domain.DifficultyEasy,
		PlayerColor: domain.ColorBlue,
		Player:      player,
	})
	if err != nil {
		t.Fatalf("SaveGame modded: %v", err)
	}

	modHeader, err := ReadSaveHeader(modPath)
	if err != nil {
		t.Fatalf("ReadSaveHeader modded: %v", err)
	}
	if len(modHeader.Mods) != 1 || modHeader.Mods[0].ID != "save-mod-test" || modHeader.Mods[0].Version != "1.2.3" {
		t.Fatalf("modded save Mods = %+v, want [save-mod-test v1.2.3]", modHeader.Mods)
	}

	listed, err := ListSaves(saveDir)
	if err != nil {
		t.Fatalf("ListSaves: %v", err)
	}
	foundModded := false
	for _, info := range listed {
		if info.GameID == "game-modded-1" {
			foundModded = true
			if len(info.Mods) != 1 || info.Mods[0].ID != "save-mod-test" {
				t.Fatalf("ListSaves modded Mods = %+v", info.Mods)
			}
		}
	}
	if !foundModded {
		t.Fatal("modded save not returned by ListSaves")
	}
}

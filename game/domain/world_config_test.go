package domain

import (
	"testing"
	"testing/fstest"

	"github.com/benprew/s30/assets"
)

func TestWorldConfigVanillaDefaults(t *testing.T) {
	if WorldCfg.WorldName != "Shandalar" {
		t.Fatalf("WorldName = %q, want Shandalar", WorldCfg.WorldName)
	}
	if WorldCfg.FinalBoss != "Arzakon" {
		t.Fatalf("FinalBoss = %q, want Arzakon", WorldCfg.FinalBoss)
	}

	wantCastles := map[ColorMask]CastleConfig{
		ColorWhite: {Name: "Citadel of Order", Rogue: "Sainted One"},
		ColorBlue:  {Name: "Tower of Knowledge", Rogue: "Astral Visionary"},
		ColorBlack: {Name: "Bastion of Power", Rogue: "Azaar - Lichlord"},
		ColorRed:   {Name: "Keep of Passion", Rogue: "Kzzy'n - The Dragon Lord"},
		ColorGreen: {Name: "Hold of Life", Rogue: "Great Druid"},
	}
	for color, want := range wantCastles {
		got, ok := WorldCfg.Castle(color)
		if !ok {
			t.Fatalf("missing castle config for color %d", color)
		}
		if got != want {
			t.Fatalf("Castle(%d) = %+v, want %+v", color, got, want)
		}
	}

	if len(WorldCfg.Cities.Prefixes) == 0 || len(WorldCfg.Cities.Postfixes) == 0 {
		t.Fatal("expected non-empty city prefixes and postfixes")
	}
	if len(WorldCfg.Dungeons.Names) == 0 {
		t.Fatal("expected non-empty dungeon names")
	}
}

func TestLoadWorldConfigOverride(t *testing.T) {
	t.Cleanup(assets.Reset)

	customTOML := `
world_name = "Jamuraa"
final_boss = "Arzakon"

[castles.white]
name = "Amber Prison"
rogue = "Sainted One"

[castles.blue]
name = "Temporal Anchor"
rogue = "Astral Visionary"

[castles.black]
name = "Aku the Tomb City"
rogue = "Azaar - Lichlord"

[castles.red]
name = "Dragons Aerie"
rogue = "Kzzy'n - The Dragon Lord"

[castles.green]
name = "Emerald Sanctum"
rogue = "Great Druid"

[cities]
prefixes = ["Femeref", "Zhalfirin"]
postfixes = ["Oasis", "Sanctum"]

[dungeons]
names = ["Tomb of Yawgmoth"]

[rules]
player_life_bonus = 5
ai_life_bonus = -2
`
	override := fstest.MapFS{
		assets.PathWorldTOML: {Data: []byte(customTOML)},
	}
	assets.SetActiveFS(assets.NewLayeredFS(assets.Layer{FS: override}, assets.Layer{FS: assets.BaseFS()}))

	cfg, err := loadWorldConfig(assets.FS())
	if err != nil {
		t.Fatalf("loadWorldConfig error: %v", err)
	}
	if cfg.WorldName != "Jamuraa" {
		t.Fatalf("WorldName = %q, want Jamuraa", cfg.WorldName)
	}
	if c, ok := cfg.Castle(ColorBlack); !ok || c.Name != "Aku the Tomb City" {
		t.Fatalf("black castle = %+v, %v", c, ok)
	}
	if cfg.Rules.PlayerLifeBonus != 5 || cfg.Rules.AILifeBonus != -2 {
		t.Fatalf("Rules = %+v, want +5/-2", cfg.Rules)
	}
}

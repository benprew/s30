package world

import (
	"encoding/json"
	"image"
	"testing"

	"github.com/benprew/s30/game/domain"
)

func TestRebuildDungeonEnemiesRepairsAllSavedCopies(t *testing.T) {
	rogue := domain.Rogues["Crusader"]
	if rogue == nil {
		t.Fatal("missing test rogue")
	}
	dungeon := &domain.Dungeon{Grid: [][]domain.DungeonTile{{{Type: domain.DungeonTileEnemy, Enemy: rogue}}}}
	level := &Level{
		Dungeons: []*domain.Dungeon{nil, dungeon},
		Tiles: [][]*Tile{{nil, {IsDungeon: true, Dungeon: dungeon}}},
		Player: &domain.Player{DungeonState: &domain.DungeonState{CurrentDungeon: dungeon}},
	}
	data, err := json.Marshal(level)
	if err != nil {
		t.Fatal(err)
	}
	var loaded Level
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatal(err)
	}
	loaded.rebuildDungeonEnemies()
	for name, d := range map[string]*domain.Dungeon{
		"list": loaded.Dungeons[1], "entrance": loaded.Tiles[0][1].Dungeon, "active": loaded.Player.DungeonState.CurrentDungeon,
	} {
		if d.Grid[0][0].Enemy != rogue {
			t.Errorf("%s dungeon still has a detached enemy", name)
		}
	}
}

func TestRelinkDungeonsSharesPointerAndBackfillsClues(t *testing.T) {
	dungeon := &domain.Dungeon{
		Name:       "Hollow Reliquary",
		Difficulty: domain.DungeonDifficultyMedium,
		Color:      domain.ColorGreen,
		MapTile:    image.Pt(1, 0),
	}
	level := &Level{
		W:        3,
		H:        1,
		Dungeons: []*domain.Dungeon{dungeon},
		Tiles: [][]*Tile{{
			{City: &domain.City{Name: "Grove", X: 0, Y: 0}},
			{IsDungeon: true, Dungeon: dungeon},
			{},
		}},
	}
	data, err := json.Marshal(level)
	if err != nil {
		t.Fatal(err)
	}
	var loaded Level
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatal(err)
	}
	loaded.relinkDungeons()
	loaded.ensureDungeonClues()

	if loaded.Tiles[0][1].Dungeon != loaded.Dungeons[0] {
		t.Fatal("tile.Dungeon was not relinked to l.Dungeons entry")
	}
	if loaded.Dungeons[0].Clues[domain.ClueLocation].Text == "" {
		t.Error("expected legacy dungeon location clue to be backfilled")
	}
	if loaded.Dungeons[0].Clues[domain.CluePopulation].Text == "" {
		t.Error("expected legacy dungeon population clue to be backfilled")
	}
	if loaded.Dungeons[0].Clues[domain.ClueEffect].Text == "" {
		t.Error("expected legacy dungeon effect clue to be backfilled")
	}
}


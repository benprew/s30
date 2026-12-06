package world

import (
	"image"
	"testing"

	"github.com/benprew/s30/game/domain"
	"github.com/hajimehoshi/ebiten/v2"
)

func TestPlaceDungeonsRespectsCount(t *testing.T) {
	l := createTestLevel(20, 20)
	l.placeDungeons(5, 3, 1, nil)
	if got := len(l.Dungeons); got != 5 {
		t.Fatalf("expected 5 dungeons, got %d", got)
	}
}

func TestPlaceDungeonsAvoidsCitiesAndWater(t *testing.T) {
	l := createTestLevel(20, 20)
	l.Tile(image.Point{5, 5}).City = &domain.City{}
	l.Tile(image.Point{6, 5}).TerrainType = TerrainWater
	l.Tile(image.Point{7, 5}).TerrainType = TerrainWater

	l.placeDungeons(5, 3, 42, nil)

	for _, d := range l.Dungeons {
		tile := l.Tile(d.MapTile)
		if tile.IsCity() {
			t.Errorf("dungeon placed on city at %v", d.MapTile)
		}
		if tile.TerrainType == TerrainWater {
			t.Errorf("dungeon placed on water at %v", d.MapTile)
		}
		if !tile.IsDungeon {
			t.Errorf("tile at %v not marked IsDungeon", d.MapTile)
		}
		if tile.Dungeon != d {
			t.Errorf("tile.Dungeon at %v does not point back to dungeon", d.MapTile)
		}
	}
}

func TestPlaceDungeonsHonorsMinDistance(t *testing.T) {
	l := createTestLevel(30, 30)
	const minDist = 4
	l.placeDungeons(8, minDist, 7, nil)

	for i, a := range l.Dungeons {
		for j, b := range l.Dungeons {
			if i == j {
				continue
			}
			d := absInt(a.MapTile.X-b.MapTile.X) + absInt(a.MapTile.Y-b.MapTile.Y)
			if d <= minDist {
				t.Errorf("dungeons %d and %d only %d apart (min %d)", i, j, d, minDist)
			}
		}
	}
}

func TestPlaceDungeonsPopulatesEnemyTilesWithRogues(t *testing.T) {
	l := createTestLevel(20, 20)
	l.placeDungeons(5, 2, 1, nil)

	enemyTiles := 0
	for _, d := range l.Dungeons {
		for y := range d.Grid {
			for x := range d.Grid[y] {
				tile := d.Grid[y][x]
				if tile.Type != domain.DungeonTileEnemy {
					continue
				}
				enemyTiles++
				if tile.Enemy == nil {
					t.Errorf("enemy tile at (%d,%d) in %s has no rogue character", x, y, d.Name)
				}
			}
		}
	}
	if enemyTiles == 0 {
		t.Fatal("expected dungeons to contain enemy tiles")
	}
}

func TestPlaceDungeonsAssignsDistinctColorsRoundRobin(t *testing.T) {
	l := createTestLevel(20, 20)
	l.placeDungeons(5, 2, 1, nil)

	seen := map[int]bool{}
	for _, d := range l.Dungeons {
		seen[int(d.Color)] = true
	}
	if len(seen) != 5 {
		t.Fatalf("expected 5 distinct dungeon colors, got %d (%v)", len(seen), seen)
	}
}

func TestPlaceDungeonsAssignsValidRandomDifficulties(t *testing.T) {
	l := createTestLevel(30, 30)
	l.placeDungeons(12, 1, 17, nil)

	seen := map[domain.DungeonDifficulty]bool{}
	for _, dungeon := range l.Dungeons {
		if dungeon.Difficulty < domain.DungeonDifficultyEasy || dungeon.Difficulty > domain.DungeonDifficultyHard {
			t.Fatalf("invalid dungeon difficulty %d", dungeon.Difficulty)
		}
		seen[dungeon.Difficulty] = true
	}
	if len(seen) < 2 {
		t.Fatalf("expected random placement to produce multiple difficulties, got %v", seen)
	}
}

func TestPlaceDungeonsCyclesOrdinarySpriteThemes(t *testing.T) {
	l := createTestLevel(20, 20)
	l.placeDungeons(5, 2, 1, nil)

	want := []domain.DungeonTheme{
		domain.DungeonThemeOne,
		domain.DungeonThemeTwo,
		domain.DungeonThemeThree,
		domain.DungeonThemeOne,
		domain.DungeonThemeTwo,
	}
	for i, dungeon := range l.Dungeons {
		if dungeon.Theme != want[i] {
			t.Errorf("dungeon %d theme = %d, want %d", i, dungeon.Theme, want[i])
		}
	}
}

func TestPlaceDungeonsPopulatesCluesAndRestrictedTreasures(t *testing.T) {
	l := createTestLevel(30, 30)
	l.Tile(image.Pt(10, 10)).City = &domain.City{Name: "Azar Haven", X: 10, Y: 10}

	l.placeDungeons(5, 3, 99, nil)

	if len(l.Dungeons) != 5 {
		t.Fatalf("expected 5 dungeons, got %d", len(l.Dungeons))
	}
	for _, d := range l.Dungeons {
		for i, c := range d.Clues {
			if c.Text == "" {
				t.Errorf("dungeon %q clue %d has empty text", d.Name, i)
			}
			if c.Revealed {
				t.Errorf("dungeon %q clue %d must start unrevealed", d.Name, i)
			}
		}
		if d.Clues[domain.ClueLocation].Type != domain.ClueLocation {
			t.Errorf("dungeon %q clue 0 type = %v, want ClueLocation", d.Name, d.Clues[0].Type)
		}
		if len(domain.DungeonTreasurePool()) > 0 && len(d.RestrictedCards) == 0 {
			t.Errorf("dungeon %q should receive restricted treasure cards", d.Name)
		}
	}
}

func TestDungeonCompassDirectionMatchesScreenGeometry(t *testing.T) {
	origin := image.Pt(1000, 1000)
	tests := []struct {
		target image.Point
		want   string
	}{
		{image.Pt(1000, 800), "North"},
		{image.Pt(1200, 800), "Northeast"},
		{image.Pt(1200, 1000), "East"},
		{image.Pt(1200, 1200), "Southeast"},
		{image.Pt(1000, 1200), "South"},
		{image.Pt(800, 1200), "Southwest"},
		{image.Pt(800, 1000), "West"},
		{image.Pt(800, 800), "Northwest"},
	}
	for _, tc := range tests {
		if got := compassDirection(origin, tc.target); got != tc.want {
			t.Errorf("compassDirection(%v, %v) = %q, want %q", origin, tc.target, got, tc.want)
		}
	}
}

func TestAddDungeonSpritesPairsSpriteWithShadowRow(t *testing.T) {
	sheet := make([][]*ebiten.Image, 4)
	for r := range 4 {
		sheet[r] = make([]*ebiten.Image, 6)
		for c := range 6 {
			sheet[r][c] = ebiten.NewImage(10, 10)
		}
	}
	for idx := range len(dungeonSpriteCoords) {
		tile := &Tile{}
		addDungeonSprites(tile, sheet, idx)
		if len(tile.positionedSprites) != 2 {
			t.Fatalf("idx %d added %d sprites, want 2", idx, len(tile.positionedSprites))
		}
		coord := dungeonSpriteCoords[idx]
		if tile.positionedSprites[0].Image != sheet[coord[0]+1][coord[1]] {
			t.Errorf("idx %d first sprite should be shadow row %d col %d", idx, coord[0]+1, coord[1])
		}
		if tile.positionedSprites[1].Image != sheet[coord[0]][coord[1]] {
			t.Errorf("idx %d second sprite should be building row %d col %d", idx, coord[0], coord[1])
		}
	}
}


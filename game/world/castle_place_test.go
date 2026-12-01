package world

import (
	"encoding/json"
	"image"
	"testing"

	"github.com/benprew/s30/game/domain"
)

func TestPlaceCastlesPlacesOnePerColor(t *testing.T) {
	l := createTestLevel(40, 40)
	l.placeCastles(1, nil, nil, nil, nil, nil)

	if got := len(l.Castles); got != 5 {
		t.Fatalf("expected 5 castles, got %d", got)
	}

	seen := map[domain.ColorMask]bool{}
	for _, c := range l.Castles {
		if seen[c.Color] {
			t.Errorf("color %s placed twice", domain.ColorMaskToString(c.Color))
		}
		seen[c.Color] = true
	}
	for _, color := range domain.GetAllAmuletColors() {
		if !seen[color] {
			t.Errorf("color %s missing", domain.ColorMaskToString(color))
		}
	}
}

func TestPlaceCastlesAttachesCastleToTile(t *testing.T) {
	l := createTestLevel(40, 40)
	l.placeCastles(2, nil, nil, nil, nil, nil)

	for _, c := range l.Castles {
		tile := l.Tile(c.MapTile)
		if tile == nil {
			t.Fatalf("tile missing at %v", c.MapTile)
			continue
		}
		if !tile.IsCastle {
			t.Errorf("tile at %v not marked IsCastle", c.MapTile)
		}
		if tile.Castle != c {
			t.Errorf("tile.Castle at %v does not point back to castle", c.MapTile)
		}
		wantCfg, _ := domain.WorldCfg.Castle(c.Color)
		if c.RogueName != wantCfg.Rogue {
			t.Errorf("color %s: rogue name %q, want %q",
				domain.ColorMaskToString(c.Color), c.RogueName, wantCfg.Rogue)
		}
	}
}

func TestPlaceCastlesHonorsMinDistance(t *testing.T) {
	l := createTestLevel(40, 40)
	l.placeCastles(3, nil, nil, nil, nil, nil)

	for i, a := range l.Castles {
		for j, b := range l.Castles {
			if i == j {
				continue
			}
			d := absInt(a.MapTile.X-b.MapTile.X) + absInt(a.MapTile.Y-b.MapTile.Y)
			if d < 6 {
				t.Errorf("castles %d (%s) and %d (%s) only %d apart",
					i, domain.ColorMaskToString(a.Color),
					j, domain.ColorMaskToString(b.Color), d)
			}
		}
	}
}

func TestPlaceCastlesAvoidsPlayerStart(t *testing.T) {
	l := createTestLevel(40, 40)
	l.placeCastles(4, nil, nil, nil, nil, nil)

	cx, cy := l.W/2, l.H/2
	for _, c := range l.Castles {
		d := absInt(c.MapTile.X-cx) + absInt(c.MapTile.Y-cy)
		if d <= castlePlayerSafeRange {
			t.Errorf("castle %s at %v within %d tiles of player start",
				domain.ColorMaskToString(c.Color), c.MapTile, castlePlayerSafeRange)
		}
	}
}

func TestPlaceCastlesAvoidsWater(t *testing.T) {
	l := createTestLevel(40, 40)
	for x := 0; x < l.W; x++ {
		l.Tile(image.Point{x, 0}).TerrainType = TerrainWater
		l.Tile(image.Point{x, 1}).TerrainType = TerrainWater
		l.Tile(image.Point{x, l.H - 1}).TerrainType = TerrainWater
	}
	l.placeCastles(5, nil, nil, nil, nil, nil)

	for _, c := range l.Castles {
		tile := l.Tile(c.MapTile)
		if tile.TerrainType == TerrainWater {
			t.Errorf("castle %s placed on water at %v",
				domain.ColorMaskToString(c.Color), c.MapTile)
		}
	}
}

func TestPlaceCastlesPrefersMatchingTerrainWithoutRepainting(t *testing.T) {
	l := createTestLevel(50, 40)
	terrains := []int{TerrainPlains, TerrainSand, TerrainMarsh, TerrainMountains, TerrainForest}
	before := make([][]int, l.H)
	for y := 0; y < l.H; y++ {
		before[y] = make([]int, l.W)
		for x := 0; x < l.W; x++ {
			terrain := terrains[x/10]
			l.Tile(image.Point{X: x, Y: y}).TerrainType = terrain
			before[y][x] = terrain
		}
	}

	l.placeCastles(6, nil, nil, nil, nil, nil)

	for _, castle := range l.Castles {
		got := l.Tile(castle.MapTile).TerrainType
		want := castleZoneTerrain[castle.Color]
		if got != want {
			t.Errorf("%s castle terrain = %d, want %d", domain.ColorMaskToString(castle.Color), got, want)
		}
	}
	for y := 0; y < l.H; y++ {
		for x := 0; x < l.W; x++ {
			if got := l.Tile(image.Point{X: x, Y: y}).TerrainType; got != before[y][x] {
				t.Fatalf("terrain at (%d,%d) changed from %d to %d", x, y, before[y][x], got)
			}
		}
	}
}

func TestCastleRoguesCoversAllColors(t *testing.T) {
	for _, color := range domain.GetAllAmuletColors() {
		cfg, ok := domain.WorldCfg.Castle(color)
		if !ok || cfg.Rogue == "" {
			t.Errorf("missing rogue mapping for %s", domain.ColorMaskToString(color))
			continue
		}
		if _, exists := domain.Rogues[cfg.Rogue]; !exists {
			t.Errorf("rogue %q for %s not found in domain.Rogues",
				cfg.Rogue, domain.ColorMaskToString(color))
		}
	}
}

func TestHandleCastleDuelOutcomeMarksDefeatedOnWin(t *testing.T) {
	l := createTestLevel(40, 40)
	l.placeCastles(7, nil, nil, nil, nil, nil)
	if len(l.Castles) == 0 {
		t.Fatal("no castles placed")
	}
	c := l.Castles[0]
	l.SetPendingCastle(c, c.MapTile)
	l.HandleCastleDuelOutcome(true)
	if !c.Defeated {
		t.Errorf("castle %s not marked defeated after win", domain.ColorMaskToString(c.Color))
	}
	if l.pendingCastle != nil {
		t.Errorf("pendingCastle not cleared after outcome")
	}
}

func TestCastleStateSurvivesJSONRoundTrip(t *testing.T) {
	l := createTestLevel(40, 40)
	l.placeCastles(11, nil, nil, nil, nil, nil)
	if len(l.Castles) == 0 {
		t.Fatal("no castles placed")
	}
	// Mark one castle defeated to ensure that bit persists.
	defeatedColor := l.Castles[0].Color
	defeatedTile := l.Castles[0].MapTile
	l.Castles[0].Defeated = true
	if tile := l.Tile(defeatedTile); tile != nil {
		tile.Castle.Defeated = true
	}

	data, err := json.Marshal(l)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got Level
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if len(got.Castles) != len(l.Castles) {
		t.Fatalf("castle count: got %d, want %d", len(got.Castles), len(l.Castles))
	}

	var foundDefeated bool
	for _, c := range got.Castles {
		if c.Color != defeatedColor {
			continue
		}
		if !c.Defeated {
			t.Errorf("castle %s should be defeated after round-trip", domain.ColorMaskToString(c.Color))
		}
		if c.MapTile != defeatedTile {
			t.Errorf("castle %s MapTile: got %v, want %v",
				domain.ColorMaskToString(c.Color), c.MapTile, defeatedTile)
		}
		foundDefeated = true
	}
	if !foundDefeated {
		t.Errorf("did not find restored castle for color %s",
			domain.ColorMaskToString(defeatedColor))
	}

	tile := got.Tile(defeatedTile)
	if tile == nil || !tile.IsCastle || tile.Castle == nil {
		t.Fatalf("tile %v lost IsCastle/Castle after round-trip", defeatedTile)
	}
	if !tile.Castle.Defeated {
		t.Errorf("tile.Castle.Defeated lost after round-trip")
	}
}

func TestHandleCastleDuelOutcomeKeepsCastleOnLoss(t *testing.T) {
	l := createTestLevel(40, 40)
	l.placeCastles(8, nil, nil, nil, nil, nil)
	if len(l.Castles) == 0 {
		t.Fatal("no castles placed")
	}
	c := l.Castles[0]
	l.SetPendingCastle(c, c.MapTile)
	l.HandleCastleDuelOutcome(false)
	if c.Defeated {
		t.Errorf("castle %s should not be defeated after loss", domain.ColorMaskToString(c.Color))
	}
	if l.pendingCastle != nil {
		t.Errorf("pendingCastle not cleared after outcome")
	}
}

func TestAllCastlesDefeated(t *testing.T) {
	l := &Level{Castles: []*domain.Castle{
		{Defeated: true},
		{Defeated: true},
	}}
	if !l.AllCastlesDefeated() {
		t.Fatal("expected all castles to be defeated")
	}

	l.Castles[1].Defeated = false
	if l.AllCastlesDefeated() {
		t.Fatal("reported victory while a castle remains")
	}

	l.Castles = nil
	if l.AllCastlesDefeated() {
		t.Fatal("an empty castle list must not complete the game")
	}
}

func TestNewCastleDungeonCreatesFreshStandardAttemptWithoutWorldEnemy(t *testing.T) {
	for _, color := range domain.GetAllAmuletColors() {
		cfg, _ := domain.WorldCfg.Castle(color)
		castle := &domain.Castle{Name: "Test Castle", Color: color, RogueName: cfg.Rogue, MapTile: image.Pt(1, 1)}
		level := &Level{}
		first, err := level.NewCastleDungeon(castle)
		if err != nil {
			t.Fatalf("%s: %v", domain.ColorMaskToString(color), err)
		}
		second, err := level.NewCastleDungeon(castle)
		if err != nil {
			t.Fatalf("%s second attempt: %v", domain.ColorMaskToString(color), err)
		}
		if first == second || &first.Grid[0][0] == &second.Grid[0][0] {
			t.Errorf("%s: re-entry reused dungeon state", domain.ColorMaskToString(color))
		}
		if len(level.Enemies) != 0 {
			t.Errorf("%s: castle entry spawned %d overworld enemies", domain.ColorMaskToString(color), len(level.Enemies))
		}
		if first.Difficulty != domain.DungeonDifficultyHard {
			t.Errorf("%s: castle difficulty = %d, want hard", domain.ColorMaskToString(color), first.Difficulty)
		}
		counts := map[domain.DungeonTileType]int{}
		bosses, restricted := 0, 0
		for y := range first.Grid {
			for x := range first.Grid[y] {
				tile := &first.Grid[y][x]
				counts[tile.Type]++
				if tile.Boss {
					bosses++
				}
				if tile.Reward != nil && tile.Reward.Type == domain.DungeonRewardRestrictedCard {
					restricted++
				}
			}
		}
		if counts[domain.DungeonTileEnemy] < 12 || counts[domain.DungeonTileEnemy] > 16 || counts[domain.DungeonTileTreasure] != 2 ||
			counts[domain.DungeonTileDice] < 1 || counts[domain.DungeonTileDice] > 3 ||
			counts[domain.DungeonTileScroll] < 1 || counts[domain.DungeonTileScroll] > 3 || bosses != 1 || restricted != 0 {
			t.Errorf("%s: enemies=%d treasure=%d dice=%d scroll=%d bosses=%d restricted=%d",
				domain.ColorMaskToString(color), counts[domain.DungeonTileEnemy], counts[domain.DungeonTileTreasure],
				counts[domain.DungeonTileDice], counts[domain.DungeonTileScroll], bosses, restricted)
		}
		level.ClearPendingCastle()
		if level.pendingCastle != nil || castle.Defeated {
			t.Errorf("%s: abandoning attempt changed castle state", domain.ColorMaskToString(color))
		}
	}
}

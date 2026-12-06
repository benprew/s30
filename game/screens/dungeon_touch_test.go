package screens

import (
	"image"
	"testing"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/domain"
)

func TestDungeonSheetSelectionUsesOrdinaryThemes(t *testing.T) {
	tests := []struct {
		theme domain.DungeonTheme
		want  string
	}{
		{domain.DungeonThemeOne, assets.PathDungeon1},
		{domain.DungeonThemeTwo, assets.PathDungeon2},
		{domain.DungeonThemeThree, assets.PathDungeon3},
	}
	for _, tc := range tests {
		dungeon := &domain.Dungeon{Color: domain.ColorRed, Theme: tc.theme}
		if got := dungeonSheetPathFor(dungeon); got != tc.want {
			t.Errorf("theme %d selected %q, want %q", tc.theme, got, tc.want)
		}
		if got := dungeonSheetRowsFor(dungeon); got != 4 {
			t.Errorf("theme %d has %d rows, want 4", tc.theme, got)
		}
	}
}

func TestDungeonBackgroundUsesLogicalScreenSize(t *testing.T) {
	background := loadDungeonBackground()
	if background.Bounds().Dx() != 1024 || background.Bounds().Dy() != 768 {
		t.Fatalf("background size = %dx%d, want 1024x768", background.Bounds().Dx(), background.Bounds().Dy())
	}
}

func TestDungeonSheetSelectionUsesColorOnlyForCastles(t *testing.T) {
	dungeon := &domain.Dungeon{Color: domain.ColorBlue, Theme: domain.DungeonThemeCastle}
	if got := dungeonSheetPathFor(dungeon); got != assets.PathDungeonU {
		t.Fatalf("blue castle selected %q, want %q", got, assets.PathDungeonU)
	}
	if got := dungeonSheetRowsFor(dungeon); got != 5 {
		t.Fatalf("castle sheet has %d rows, want 5", got)
	}
}

func TestBossSpriteColumnFacesAdjoiningCorridor(t *testing.T) {
	directions := []struct {
		name  string
		delta image.Point
		want  int
	}{
		{"down", image.Pt(0, 1), 1},
		{"left", image.Pt(-1, 0), 2},
		{"right", image.Pt(1, 0), 3},
		{"up", image.Pt(0, -1), 4},
	}
	for _, tc := range directions {
		t.Run(tc.name, func(t *testing.T) {
			grid := makeWallsForBossTest(3)
			center := image.Pt(1, 1)
			grid[center.Y][center.X].Type = domain.DungeonTileEnemy
			p := center.Add(tc.delta)
			grid[p.Y][p.X].Type = domain.DungeonTileEmpty
			dungeon := &domain.Dungeon{Grid: grid}
			if got := bossSpriteColumn(dungeon, center); got != tc.want {
				t.Fatalf("got column %d, want %d", got, tc.want)
			}
		})
	}
}

func makeWallsForBossTest(size int) [][]domain.DungeonTile {
	grid := make([][]domain.DungeonTile, size)
	for y := range grid {
		grid[y] = make([]domain.DungeonTile, size)
		for x := range grid[y] {
			grid[y][x].Type = domain.DungeonTileWall
		}
	}
	return grid
}

func TestDungeonPointerDirection(t *testing.T) {
	origin := image.Pt(400, 300)
	tests := []struct {
		name    string
		point   image.Point
		clicked bool
		dx, dy  int
	}{
		{name: "not clicked", point: image.Pt(500, 300)},
		{name: "dead zone", point: image.Pt(410, 300), clicked: true},
		{name: "up left", point: image.Pt(368, 284), clicked: true, dx: -1},
		{name: "up right", point: image.Pt(432, 284), clicked: true, dy: -1},
		{name: "down right", point: image.Pt(432, 316), clicked: true, dx: 1},
		{name: "down left", point: image.Pt(368, 316), clicked: true, dy: 1},
		{name: "far right resolves toward down right", point: image.Pt(500, 300), clicked: true, dx: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dx, dy := dungeonPointerDirection(test.point, origin, test.clicked)
			if dx != test.dx || dy != test.dy {
				t.Fatalf("direction = (%d, %d), want (%d, %d)", dx, dy, test.dx, test.dy)
			}
		})
	}
}

func TestDungeonWallBitmasksMatchIsometricNeighbors(t *testing.T) {
	// 3x3 open room surrounded by walls (out of bounds counts as wall).
	grid := makeWallsForBossTest(3)
	center := image.Pt(1, 1)
	grid[center.Y][center.X].Type = domain.DungeonTileEmpty
	d := &domain.Dungeon{Grid: grid}

	// Surrounded by 4 walls: NE(1,0) and NW(0,1) -> backMask 3; SE(2,1) and SW(1,2) -> frontMask 3.
	if got := backWallMask(d, 1, 1); got != 3 {
		t.Fatalf("enclosed tile backWallMask = %d, want 3", got)
	}
	if got := frontWallMask(d, 1, 1); got != 3 {
		t.Fatalf("enclosed tile frontWallMask = %d, want 3", got)
	}

	// Open NE (1,0) and SE (2,1): only NW (bit 2) and SW (bit 2) remain walls.
	grid[0][1].Type = domain.DungeonTileEmpty
	grid[1][2].Type = domain.DungeonTileEmpty
	if got := backWallMask(d, 1, 1); got != 2 {
		t.Fatalf("open NE backWallMask = %d, want 2", got)
	}
	if got := frontWallMask(d, 1, 1); got != 2 {
		t.Fatalf("open SE frontWallMask = %d, want 2", got)
	}

	// Open NW (0,1) and SW (1,2): no adjacent walls left.
	grid[1][0].Type = domain.DungeonTileEmpty
	grid[2][1].Type = domain.DungeonTileEmpty
	if got := backWallMask(d, 1, 1); got != 0 {
		t.Fatalf("open room backWallMask = %d, want 0", got)
	}
	if _, _, ok := frontWallCell(d, 1, 1); ok {
		t.Fatal("open room should not draw a front wall overlay")
	}
}

func TestDungeonBackAndFrontWallCellMapping(t *testing.T) {
	grid := makeWallsForBossTest(3)
	grid[1][1].Type = domain.DungeonTileEmpty
	d := &domain.Dungeon{Grid: grid}

	row, col := backWallCell(d, 1, 1)
	if (row != 0 && row != 2) || (col != 3 && col != 7) {
		t.Fatalf("backWallCell(enclosed) = (%d, %d), want row in {0,2} and col in {3,7}", row, col)
	}

	fRow, fCol, ok := frontWallCell(d, 1, 1)
	if !ok {
		t.Fatal("expected front wall overlay on enclosed tile")
	}
	if (fRow != 1 && fRow != 3) || (fCol != 3 && fCol != 7) {
		t.Fatalf("frontWallCell(enclosed) = (%d, %d), want row in {1,3} and col in {3,7}", fRow, fCol)
	}
}

func TestShouldDrawWallPillarRequiresTwoRevealedWalkableNeighbors(t *testing.T) {
	grid := makeWallsForBossTest(3)
	// Outer wall next to only 1 revealed corridor: do not draw pillar.
	grid[0][1].Type = domain.DungeonTileEmpty
	grid[0][1].Seen = true
	d := &domain.Dungeon{Grid: grid}
	if shouldDrawWallPillar(d, 1, 1) {
		t.Fatal("wall with 1 revealed neighbor must not draw bedrock pillar")
	}

	// Second revealed neighbor makes it an interior pillar between corridors.
	grid[1][2].Type = domain.DungeonTileEmpty
	grid[1][2].Seen = true
	if !shouldDrawWallPillar(d, 1, 1) {
		t.Fatal("wall with 2 revealed walkable neighbors must draw bedrock pillar")
	}
}


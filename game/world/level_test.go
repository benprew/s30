package world

import (
	"image"
	"testing"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/domain"
	"github.com/hajimehoshi/ebiten/v2"
)

// Helper function to create a simple level for testing
func createTestLevel(w, h int) *Level {
	l := &Level{
		W:     w,
		H:     h,
		Tiles: make([][]*Tile, h),
		// Initialize other fields if necessary for the function being tested
		// roadSprites, roadSpriteInfo might not be needed for BFS logic itself
	}
	for y := range h {
		l.Tiles[y] = make([]*Tile, w)
		for x := range w {
			// Default to Plains, can be overridden in tests
			l.Tiles[y][x] = &Tile{TerrainType: TerrainPlains}
		}
	}
	return l
}

func TestUpdateWorldBlocksMovementIntoWater(t *testing.T) {
	level := createTestLevel(2, 1)
	level.TileWidth, level.TileHeight = 200, 100
	level.Tile(image.Pt(1, 0)).TerrainType = TerrainWater
	level.Player = &domain.Player{Food: 1}
	level.Player.MoveSpeed = 1
	start := image.Pt(199, 25)
	level.Player.SetLoc(start)

	if err := level.UpdateWorld(Input{MoveDirBits: domain.DirRight}); err != nil {
		t.Fatal(err)
	}
	if got := level.Player.Loc(); got != start || level.Player.IsMoving {
		t.Fatalf("blocked player at %v, moving = %v", got, level.Player.IsMoving)
	}
	if level.Player.TimeAccumulator != 0 || level.Player.FoodAccumulator != 0 {
		t.Fatal("blocked movement counted as travel")
	}
}

func TestUpdateWorldTriggersEncounterOnEntry(t *testing.T) {
	level := createTestLevel(2, 2)
	level.TileWidth, level.TileHeight = 200, 100
	level.Player = &domain.Player{Food: 1}
	level.Player.MoveSpeed = 1
	encounter := RandomEncounter{Tile: image.Pt(0, 0), Type: EncounterLand, TerrainType: TerrainPlains}
	level.RandomEncounters = []RandomEncounter{encounter}
	start := level.TileToPixel(encounter.Tile).Sub(image.Pt(EncounterTriggerDist, 0))
	level.Player.SetLoc(start)

	if err := level.UpdateWorld(Input{}); err != nil {
		t.Fatal(err)
	}
	if level.RandomEncounterPending() || level.Player.Loc() != start {
		t.Fatal("idle player entered encounter")
	}
	if err := level.UpdateWorld(Input{MoveDirBits: domain.DirRight}); err != nil {
		t.Fatal(err)
	}
	if got, ok := level.TakeRandomEncounterDetails(); !ok || got != encounter {
		t.Fatalf("encounter = %+v, pending = %v, want %+v", got, ok, encounter)
	}
	if len(level.RandomEncounters) != 0 {
		t.Fatal("land encounter remained on the map")
	}
}

func TestConnectCityBFS(t *testing.T) {
	testCases := []struct {
		name           string
		levelSetup     func(*Level) // Function to modify the base level for the test case
		start          image.Point
		expectedPath   []image.Point     // nil if no path expected
		roadSprites    [][]*ebiten.Image // Sprites for roads
		roadSpriteInfo [][]string        // Maps sprite index to direction string (e.g., "N", "NE")
	}{
		{
			name: "Simple direct path to road",
			levelSetup: func(l *Level) {
				l.Tile(image.Point{3, 1}).AddRoadSprite(l.roadSprites[0][1])
			},
			start:        image.Point{X: 1, Y: 1},
			expectedPath: []image.Point{{X: 1, Y: 1}, {X: 2, Y: 1}, {X: 3, Y: 1}},
		},
		{
			name: "Simple direct path to city",
			levelSetup: func(l *Level) {
				l.Tile(image.Point{1, 3}).City = &domain.City{} // Target city
			},
			start:        image.Point{X: 1, Y: 1},
			expectedPath: []image.Point{{X: 1, Y: 1}, {X: 1, Y: 3}}, // go south 1
		},
		{
			name: "Path around water obstacle",
			levelSetup: func(l *Level) {
				l.Tile(image.Point{2, 1}).TerrainType = TerrainWater // Obstacle
				l.Tile(image.Point{4, 1}).AddRoadSprite(l.roadSprites[0][1])
			},
			start: image.Point{X: 1, Y: 1},
			// Expected path might vary slightly based on diagonal preference, this is one possibility
			expectedPath: []image.Point{{X: 4, Y: 1}, {X: 3, Y: 1}, {X: 3, Y: 2}, {X: 2, Y: 2}, {X: 1, Y: 1}},
			// Alternative if diagonals are preferred: {{X: 1, Y: 1}, {X: 2, Y: 2}, {X: 3, Y: 1}} - depends on BFS neighbor order
		},
		// {
		// 	name: "Path to nearest target (road closer than city)",
		// 	levelSetup: func(l *Level) {
		// 		l.Tile(image.Point{3, 1}).AddRoadSprite(l.roadSprites[0][1]) // Closer target (road)
		// 		l.Tile(image.Point{1, 4}).IsCity = true                      // Further target (city)
		// 	},
		// 	start:        image.Point{X: 1, Y: 1},
		// 	expectedPath: []image.Point{{X: 1, Y: 1}, {X: 2, Y: 1}, {X: 3, Y: 1}},
		// },
		// {
		// 	name: "Path to nearest target (city closer than road)",
		// 	levelSetup: func(l *Level) {
		// 		l.Tile(image.Point{4, 4}).AddRoadSprite(l.roadSprites[0][1]) // Further target (road)
		// 		l.Tile(image.Point{1, 3}).IsCity = true                      // Closer target (city)
		// 	},
		// 	start:        image.Point{X: 1, Y: 1},
		// 	expectedPath: []image.Point{{X: 1, Y: 1}, {X: 1, Y: 2}, {X: 1, Y: 3}},
		// },
		// {
		// 	name: "Start on a road tile (should find nearest other road/city)",
		// 	levelSetup: func(l *Level) {
		// 		l.Tile(image.Point{1, 1}).AddRoadSprite(l.roadSprites[0][1]) // Start is also a road
		// 		l.Tile(image.Point{3, 1}).AddRoadSprite(l.roadSprites[0][1]) // Target road
		// 		l.Tile(image.Point{1, 3}).IsCity = true                      // Another potential target
		// 	},
		// 	start:        image.Point{X: 1, Y: 1},
		// 	expectedPath: []image.Point{{X: 1, Y: 1}, {X: 2, Y: 1}, {X: 3, Y: 1}}, // Path to the nearest *other* target
		// },
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			// Create a fresh level for each test case
			level := createTestLevel(5, 5) // Use a 5x5 grid for these tests
			level.Tile(image.Point{1, 1}).City = &domain.City{}

			roads, _ := loadWorldSheet(6, 2, assets.PathRoads)
			// Store roads and info in the level struct
			level.roadSprites = roads
			// Define the mapping from sprite sheet index to compass direction exit point.
			// Based on Roads.spr.png layout (6 columns, 2 rows)
			level.roadSpriteInfo = [][]string{
				// Row 0: Primarily diagonal and S/SW exits
				{"", "NE", "E", "SE", "S", "SW"}, // Indices 0,0 to 0,5
				// Row 1: Primarily cardinal (except E) and NW exits
				{"W", "NW", "N", "", "", ""}, // Indices 1,0 to 1,5 (Note: some might be empty based on the 6x2 sheet)
			}

			// Apply the specific setup for this test case
			if tc.levelSetup != nil {
				tc.levelSetup(level)
			}

			PrintLevel(level)

			// Override the panic behavior for testing "no path" cases
			defer func() {
				if r := recover(); r != nil {
					// If we expected no path (nil), a panic is acceptable ONLY IF it's the specific "no target" panic
					if tc.expectedPath != nil {
						t.Errorf("connectCityBFS panicked unexpectedly: %v", r)
					} else {
						// Check if the panic message matches the expected one
						expectedPanicMsg := "Warning: BFS from" // Check prefix
						if panicMsg, ok := r.(string); !ok || len(panicMsg) < len(expectedPanicMsg) || panicMsg[:len(expectedPanicMsg)] != expectedPanicMsg {
							t.Errorf("connectCityBFS panicked with unexpected message: %v", r)
						}
						// If expected path is nil and panic occurred as expected, test passes for this aspect.
					}
				}
			}()

			// Run the BFS
			actualPath := level.connectCityBFS(tc.start)

			// Compare the actual path with the expected path
			if len(actualPath) != len(tc.expectedPath) {
				t.Errorf("connectCityBFS(%v) = %v, want %v", tc.start, actualPath, tc.expectedPath)
			}

			// Additional check: If a path was found, ensure the end tile is actually a target
			if len(actualPath) > 0 {
				endPoint := actualPath[0]
				endTile := level.Tile(endPoint)
				if endTile == nil || endPoint == tc.start || (!endTile.IsCity() && !endTile.IsRoad()) {
					t.Errorf("connectCityBFS path endpoint %v is not a valid target (city or road) %v", endPoint, endTile)
				}
			}
		})
	}
}

func TestConnectCityBFSUsesLowerCostTerrain(t *testing.T) {
	level := createTestLevel(7, 7)
	start := image.Point{X: 1, Y: 2}
	target := image.Point{X: 5, Y: 2}
	level.Tile(start).City = &domain.City{}
	level.Tile(target).roadSprites = []*ebiten.Image{ebiten.NewImage(1, 1)}
	for x := 2; x < 5; x++ {
		level.Tile(image.Point{X: x, Y: 2}).TerrainType = TerrainMountains
	}

	path := level.connectCityBFS(start)
	for _, position := range path[1 : len(path)-1] {
		if level.Tile(position).TerrainType == TerrainMountains {
			t.Fatalf("weighted path crossed mountain tile %v: %v", position, path)
		}
	}
}

func TestPlayerCannotLeaveLevel(t *testing.T) {
	l := createTestLevel(10, 20)
	l.TileWidth, l.TileHeight = 206, 102
	player := &domain.Player{Food: 10}
	player.MoveSpeed = 1
	for _, tc := range []struct {
		start image.Point
		dir   int
	}{
		{image.Pt(0, 75), domain.DirLeft},
		{image.Pt(l.LevelW()-1, 75), domain.DirRight},
		{image.Pt(500, 0), domain.DirUp},
		{image.Pt(500, l.LevelH()-1), domain.DirDown},
	} {
		player.SetLoc(tc.start)
		player.Update(tc.dir, l.IsWaterAtPixel)
		if got := player.Loc(); got != tc.start {
			t.Errorf("player left the level at %v from %v", got, tc.start)
		}
	}
}

func TestTileToPixel(t *testing.T) {
	// Initialize a level with known tile dimensions
	l := &Level{
		TileWidth:  200,
		TileHeight: 100,
	}

	testCases := []struct {
		x, y         int
		wantX, wantY int
	}{
		{0, 0, 100, 50},  // Row 0, Col 0: px=0, py=0 -> center (100, 50)
		{1, 0, 300, 50},  // Row 0, Col 1: px=200, py=0 -> center (300, 50)
		{0, 1, 200, 100}, // Row 1, Col 0: px=0+100, py=50 -> center (200, 100)
		{1, 1, 400, 100}, // Row 1, Col 1: px=200+100, py=50 -> center (400, 100)
		{0, 2, 100, 150}, // Row 2, Col 0: px=0, py=100 -> center (100, 150)
		{2, 3, 600, 200}, // Row 3, Col 2: px=400+100, py=150 -> center (600, 200)
	}

	for _, tc := range testCases {
		got := l.TileToPixel(image.Point{X: tc.x, Y: tc.y})
		if got.X != tc.wantX || got.Y != tc.wantY {
			t.Errorf("TileToPixel(%d, %d) = (%d, %d), want (%d, %d)", tc.x, tc.y, got.X, got.Y, tc.wantX, tc.wantY)
		}
	}
}

func TestRenderZigzagDrawsAllTerrainBeforeObjects(t *testing.T) {
	level := createTestLevel(3, 3)
	level.TileWidth = 206
	level.TileHeight = 102
	level.Viewport = Viewport{Width: 1000, Height: 1000}

	var drawEvents []string
	for y := 0; y < level.H; y++ {
		for x := 0; x < level.W; x++ {
			tilePos := image.Point{X: x, Y: y}
			tile := level.Tile(tilePos)
			tile.onDrawTerrain = func() {
				drawEvents = append(drawEvents, "terrain")
			}
			tile.onDrawObjects = func() {
				drawEvents = append(drawEvents, "objects")
			}
		}
	}

	screen := ebiten.NewImage(1000, 1000)
	center := level.Viewport.Center()
	level.RenderZigzag(screen, center.X, center.Y, 500, 500)

	firstObjectIdx := -1
	for i, ev := range drawEvents {
		if ev == "objects" {
			firstObjectIdx = i
			break
		}
	}
	if firstObjectIdx == -1 {
		t.Fatal("expected at least one object draw event")
	}

	for i := firstObjectIdx + 1; i < len(drawEvents); i++ {
		if drawEvents[i] == "terrain" {
			t.Fatalf("terrain rendered after object at index %d (first object at index %d)", i, firstObjectIdx)
		}
	}
}

func TestConnectCityBFSDoesNotJumpAcrossWaterChannel(t *testing.T) {
	t.Run("takes land detour instead of jumping over water row", func(t *testing.T) {
		level := createTestLevel(5, 5)
		start := image.Point{X: 2, Y: 1}
		target := image.Point{X: 2, Y: 3}
		level.Tile(start).City = &domain.City{}
		level.Tile(target).City = &domain.City{}

		// For odd row y=1 -> y=3, the two bridging tiles on y=2 are (2,2) and (3,2).
		level.Tile(image.Point{X: 2, Y: 2}).TerrainType = TerrainWater
		level.Tile(image.Point{X: 3, Y: 2}).TerrainType = TerrainWater

		path := level.connectCityBFS(start)
		if len(path) < 2 {
			t.Fatalf("expected detour path, got %v", path)
		}
		for i := 0; i < len(path)-1; i++ {
			dx := absInt(path[i+1].X - path[i].X)
			dy := absInt(path[i+1].Y - path[i].Y)
			if dy > 1 || (dx == 1 && dy == 0) {
				// Ensure no step jumps directly from (2,1) to (2,3) across water.
				if (path[i] == start && path[i+1] == target) || (path[i] == target && path[i+1] == start) {
					t.Fatalf("road jumped directly across water channel: %v", path)
				}
			}
		}
	})

	t.Run("returns nil instead of panicking for isolated city", func(t *testing.T) {
		level := createTestLevel(5, 5)
		start := image.Point{X: 2, Y: 2}
		level.Tile(start).City = &domain.City{}
		for _, dir := range Directions[start.Y%2] {
			if tile := level.Tile(start.Add(dir)); tile != nil {
				tile.TerrainType = TerrainWater
			}
		}

		path := level.connectCityBFS(start)
		if path != nil {
			t.Fatalf("expected nil path for isolated city, got %v", path)
		}
	})
}

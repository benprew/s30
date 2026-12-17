package world

import (
	"fmt"
	"image"
	"math/rand"
	"reflect"
	"sort"
	"testing"

	"github.com/benprew/s30/game/domain"
)

func TestGenerateTerrainBandsIsDeterministic(t *testing.T) {
	first := generateTerrainBands(47, 63, 12345)
	second := generateTerrainBands(47, 63, 12345)

	if !reflect.DeepEqual(first, second) {
		t.Fatal("the same seed produced different terrain")
	}
}

func TestGenerateTerrainBandsKeepsWaterBorder(t *testing.T) {
	bands := generateTerrainBands(47, 63, 12345)
	for y := range bands {
		for x := range bands[y] {
			if x >= 2 && y >= 2 && x < len(bands[y])-2 && y < len(bands)-2 {
				continue
			}
			if bands[y][x] != TerrainBandWater {
				t.Errorf("border tile (%d,%d) = %v, want water", x, y, bands[y][x])
			}
		}
	}
}

func TestGenerateTerrainBandsKeepsOneLandmass(t *testing.T) {
	bands := generateTerrainBands(47, 63, 12345)
	want := countLandBands(bands)
	if want == 0 {
		t.Fatal("generated map contains no land")
	}

	start, ok := firstLandBand(bands)
	if !ok {
		t.Fatal("generated map contains no land")
	}
	got := reachableLandBands(bands, start)
	if got != want {
		t.Fatalf("reachable land = %d, total land = %d", got, want)
	}
}

func TestGenerateTerrainBandsIncludesCastleBiomes(t *testing.T) {
	for seed := range int64(20) {
		bands := generateTerrainBands(47, 63, seed)
		wanted := map[int]bool{
			TerrainSand:      false,
			TerrainMarsh:     false,
			TerrainPlains:    false,
			TerrainForest:    false,
			TerrainMountains: false,
		}
		for _, row := range bands {
			for _, band := range row {
				if _, ok := wanted[band.properties().terrain]; ok {
					wanted[band.properties().terrain] = true
				}
			}
		}
		for terrain, found := range wanted {
			if !found {
				t.Errorf("seed %d generated no terrain type %d", seed, terrain)
			}
		}
	}
}

func TestTerrainDecorationPlanUsesStableTwoObjects(t *testing.T) {
	first := terrainDecorationPlan(12345, image.Point{X: 13, Y: 17}, TerrainBandForest, 206)
	second := terrainDecorationPlan(12345, image.Point{X: 13, Y: 17}, TerrainBandForest, 206)

	if !reflect.DeepEqual(first, second) {
		t.Fatalf("decoration plan changed: first=%v second=%v", first, second)
	}
	if len(first) != 2 {
		t.Fatalf("decoration count = %d, want 2", len(first))
	}
	if first[0].Variant < 0 || first[0].Variant >= 11 || first[1].Variant < 0 || first[1].Variant >= 11 {
		t.Fatalf("invalid variants: %v", first)
	}
	if first[0].OffsetX == first[1].OffsetX {
		t.Fatalf("objects should be placed on different sides: %v", first)
	}
}

func TestSandDecorationsStayCentered(t *testing.T) {
	decorations := terrainDecorationPlan(12345, image.Point{X: 13, Y: 17}, TerrainBandSand, 206)
	if len(decorations) != 2 {
		t.Fatalf("decoration count = %d, want 2", len(decorations))
	}
	if decorations[0].OffsetX != 0 || decorations[1].OffsetX != 0 || decorations[0].OffsetY != decorations[1].OffsetY {
		t.Fatalf("sand decorations are not centered: %v", decorations)
	}
}

func TestTerrainBandProperties(t *testing.T) {
	tests := []struct {
		band      TerrainBand
		terrain   int
		secondary bool
		column    int
		base      terrainBase
	}{
		{TerrainBandWater, TerrainWater, false, -1, terrainBaseWater},
		{TerrainBandSand, TerrainSand, false, 1, terrainBaseSand},
		{TerrainBandSandMarsh, TerrainSand, true, 0, terrainBaseWater},
		{TerrainBandMarsh, TerrainMarsh, false, 0, terrainBaseMarsh},
		{TerrainBandMarshPlains, TerrainPlains, true, 1, terrainBasePlains},
		{TerrainBandPlains, TerrainPlains, false, 4, terrainBasePlains},
		{TerrainBandPlainsForest, TerrainPlains, true, 2, terrainBasePlains},
		{TerrainBandForest, TerrainForest, false, 2, terrainBasePlains},
		{TerrainBandForestMountains, TerrainForest, true, 3, terrainBasePlains},
		{TerrainBandMountains, TerrainMountains, false, 3, terrainBasePlains},
	}

	for _, tt := range tests {
		props := tt.band.properties()
		if props.terrain != tt.terrain || props.secondary != tt.secondary || props.column != tt.column || props.base != tt.base {
			t.Errorf("%v properties = %+v", tt.band, props)
		}
	}
}

func TestLandmarkPlacementIsDeterministic(t *testing.T) {
	const seed = int64(98765)
	first := generatedLandmarkSnapshot(seed)
	second := generatedLandmarkSnapshot(seed)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("landmarks differ for the same seed:\nfirst: %v\nsecond: %v", first, second)
	}
}

func generatedLandmarkSnapshot(seed int64) []string {
	level := createTestLevel(47, 63)
	level.GenerationSeed = seed
	validLocations := level.mapTerrainTypes(generateTerrainBands(level.W, level.H, seed))
	level.placeCastles(seed+1, nil, nil, nil, nil, nil)
	level.placeCities(validLocations, nil, 35, 6, rand.New(rand.NewSource(seed+2)))
	level.placeDungeons(5, 3, seed+3, nil)

	snapshot := make([]string, 0, len(level.Castles)+len(level.Dungeons)+35)
	for _, castle := range level.Castles {
		snapshot = append(snapshot, fmt.Sprintf("castle:%d:%d:%d", castle.Color, castle.MapTile.X, castle.MapTile.Y))
	}
	for y := 0; y < level.H; y++ {
		for x := 0; x < level.W; x++ {
			if city := level.Tile(image.Point{X: x, Y: y}).City; city != nil {
				snapshot = append(snapshot, fmt.Sprintf("city:%d:%d:%s:%d", x, y, city.Name, city.AmuletColor))
			}
		}
	}
	for _, dungeon := range level.Dungeons {
		snapshot = append(snapshot, fmt.Sprintf("dungeon:%d:%d:%d", dungeon.MapTile.X, dungeon.MapTile.Y, dungeon.Difficulty))
	}
	sort.Strings(snapshot)
	return snapshot
}

func TestNewLevelWithSeedBuildsTerrainObjectsAndTransitions(t *testing.T) {
	level, err := NewLevelWithSeed(&domain.Player{}, 12345)
	if err != nil {
		t.Fatal(err)
	}
	if len(level.Castles) != 5 || len(level.Dungeons) != 5 {
		t.Fatalf("landmark counts: castles=%d dungeons=%d", len(level.Castles), len(level.Dungeons))
	}

	var cities, roads, transitions, decoratedTiles int
	for y := 0; y < level.H; y++ {
		for x := 0; x < level.W; x++ {
			position := image.Point{X: x, Y: y}
			tile := level.Tile(position)
			if tile.IsCity() {
				cities++
			}
			if tile.IsRoad() {
				roads++
			}
			if len(tile.transitionSprites) > 0 {
				transitions++
			}
			wantTransitionSprites := expectedTerrainTransitionCount(level, position)
			if len(tile.transitionSprites) != wantTransitionSprites {
				t.Fatalf("tile %v has %d transition sprites, want %d", position, len(tile.transitionSprites), wantTransitionSprites)
			}
			if len(tile.terrainSprites) == 4 {
				decoratedTiles++
			}
		}
	}
	if cities != 35 || roads == 0 || transitions == 0 || decoratedTiles == 0 {
		t.Fatalf("generated features: cities=%d roads=%d transitions=%d decorated=%d", cities, roads, transitions, decoratedTiles)
	}
}

func TestRetainMainLandmassDropsPeninsulaCutOffByDiagonalWater(t *testing.T) {
	bands := make([][]TerrainBand, 6)
	for y := range bands {
		bands[y] = make([]TerrainBand, 6)
		for x := range bands[y] {
			bands[y][x] = TerrainBandWater
		}
	}

	// Main continent around center (3, 3) and surrounding edge-connected tiles.
	bands[3][3] = TerrainBandPlains
	bands[4][3] = TerrainBandPlains
	bands[4][4] = TerrainBandPlains
	// Peninsula at (3, 1) and (3, 0): only touches (3, 3) via {0, -2} across water row y=2.
	bands[1][3] = TerrainBandPlains
	bands[0][3] = TerrainBandPlains

	retainMainLandmass(bands)

	if bands[3][3] == TerrainBandWater {
		t.Fatal("expected mainland center to remain land")
	}
	if bands[1][3] != TerrainBandWater || bands[0][3] != TerrainBandWater {
		t.Fatalf("expected isolated peninsula to be removed, got (3,1)=%v (3,0)=%v", bands[1][3], bands[0][3])
	}
}

func TestPlayerCanEnterSouthernCity(t *testing.T) {
	level := placeTestCities(1)
	level.TileWidth, level.TileHeight = 206, 102
	level.SetViewport(Viewport{X: 100, Y: 75, Width: 820, Height: 425})
	level.Player = &domain.Player{Food: 10}
	level.Player.MoveSpeed = 1
	city := image.Pt(22, 60)
	if !level.Tile(city).IsCity() {
		t.Fatalf("expected a city at %v", city)
	}
	destination := level.TileToPixel(city).Sub(image.Pt(0, level.TileHeight/4))
	level.Player.SetLoc(destination.Sub(image.Pt(0, 100)))
	for range 100 {
		level.Player.Update(domain.DirDown, level.IsWaterAtPixel)
	}
	if err := level.UpdateWorld(); err != nil {
		t.Fatal(err)
	}
	if got := level.CharacterTile(); got != city {
		t.Fatalf("player reached %v, want city %v", got, city)
	}
	if got := level.Player.Loc(); got != destination {
		t.Fatalf("player position = %v, want %v", got, destination)
	}
	if got := level.cameraCenter().Y; got != 3000 {
		t.Fatalf("camera Y = %d, want 3000", got)
	}
}

func TestGeneratedLandmarksAreWalkableFromMainland(t *testing.T) {
	for seed := int64(1); seed <= 100; seed++ {
		level := createTestLevel(47, 63)
		level.TileWidth = 206
		level.TileHeight = 102
		level.GenerationSeed = seed

		bands := generateTerrainBands(level.W, level.H, seed)
		validLocations := level.mapTerrainTypes(bands)
		level.placeCastles(seed+1, nil, nil, nil, nil, nil)
		level.placeCities(validLocations, nil, 35, 6, rand.New(rand.NewSource(seed+2)))
		level.placeDungeons(5, 3, seed+3, nil)

		start, ok := landBandNearestCenter(bands)
		if !ok {
			t.Fatalf("seed %d: no mainland start tile found", seed)
		}

		tileStripCenter := func(p image.Point) image.Point {
			return image.Point{
				X: p.X*level.TileWidth + (p.Y%2)*(level.TileWidth/2) + level.TileWidth/2,
				Y: p.Y*(level.TileHeight/2) + level.TileHeight/4,
			}
		}

		walkable := map[image.Point]bool{start: true}
		queue := []image.Point{start}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			curPx := tileStripCenter(cur)
			for _, dir := range walkableDirections(cur.Y) {
				next := cur.Add(dir)
				if walkable[next] {
					continue
				}
				tile := level.Tile(next)
				if tile == nil || tile.TerrainType == TerrainWater {
					continue
				}
				nextPx := tileStripCenter(next)
				blocked := false
				for step := 1; step < 8; step++ {
					pt := image.Point{
						X: curPx.X + (nextPx.X-curPx.X)*step/8,
						Y: curPx.Y + (nextPx.Y-curPx.Y)*step/8,
					}
					if level.IsWaterAtPixel(pt) {
						blocked = true
						break
					}
				}
				if blocked {
					continue
				}
				walkable[next] = true
				queue = append(queue, next)
			}
		}

		for y := 0; y < level.H; y++ {
			for x := 0; x < level.W; x++ {
				pos := image.Point{X: x, Y: y}
				tile := level.Tile(pos)
				if tile.IsCity() && !walkable[pos] {
					t.Fatalf("seed %d: city %q at %v is not reachable on foot", seed, tile.City.Name, pos)
				}
			}
		}
		for _, castle := range level.Castles {
			if !walkable[castle.MapTile] {
				t.Fatalf("seed %d: castle %q at %v is not reachable on foot", seed, castle.Name, castle.MapTile)
			}
		}
		for _, dungeon := range level.Dungeons {
			if !walkable[dungeon.MapTile] {
				t.Fatalf("seed %d: dungeon %q at %v is not reachable on foot", seed, dungeon.Name, dungeon.MapTile)
			}
		}
	}
}

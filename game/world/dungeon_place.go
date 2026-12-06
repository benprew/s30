package world

import (
	"image"
	"math"
	"math/rand"

	"github.com/benprew/s30/game/domain"
	"github.com/hajimehoshi/ebiten/v2"
)

// dungeonSpriteCoords selects dungeon entrance cells in Locatn03.spr.png.
// Rows 0 and 2 hold building sprites; rows 1 and 3 hold their matching shadows.
var dungeonSpriteCoords = [][2]int{
	{0, 4},
	{0, 5},
	{2, 0},
	{2, 1},
	{2, 2},
	{2, 3},
	{2, 4},
	{2, 5},
}

// dungeonColors is the cycle order used when assigning a color to each
// generated dungeon. We round-robin through the five MTG colors so a small
// number of dungeons still spans the color wheel.
var dungeonColors = []domain.ColorMask{
	domain.ColorWhite,
	domain.ColorBlue,
	domain.ColorBlack,
	domain.ColorRed,
	domain.ColorGreen,
}

// placeDungeons selects up to numDungeons land tiles, generates a Dungeon for
// each, and attaches it to both the world tile and the Level's Dungeons slice.
// Dungeon tiles are kept at minDistance from each other and from city tiles.
// dungeonSprites may be nil (e.g. in tests) — when supplied, a sprite is added
// to each placed tile so the entrance is visible on the world map.
func (l *Level) placeDungeons(numDungeons, minDistance int, seed int64, dungeonSprites [][]*ebiten.Image) {
	if numDungeons <= 0 {
		return
	}

	candidates := l.dungeonCandidateTiles()
	if len(candidates) == 0 {
		return
	}

	rng := rand.New(rand.NewSource(seed))
	rng.Shuffle(len(candidates), func(i, j int) {
		candidates[i], candidates[j] = candidates[j], candidates[i]
	})

	cityLocs := l.cityTileLocations()
	castleLocs := l.castleTileLocations()
	placed := []image.Point{}

	// Dice grant a card from the player's own deck (lands excluded), so the
	// pool is shared across every dungeon placed in this world.
	var diceCardPool []*domain.Card
	if l.Player != nil {
		diceCardPool = l.Player.GetDuelDeck().NonLandCards()
	}

	treasurePool := domain.DungeonTreasurePool()
	if len(treasurePool) > 0 {
		treasurePool = append([]*domain.Card(nil), treasurePool...)
		rng.Shuffle(len(treasurePool), func(i, j int) {
			treasurePool[i], treasurePool[j] = treasurePool[j], treasurePool[i]
		})
	}
	treasureCursor := 0

	for _, loc := range candidates {
		if len(placed) >= numDungeons {
			break
		}
		if !farFrom(loc, cityLocs, minDistance) || !farFrom(loc, placed, minDistance) {
			continue
		}
		if !farFrom(loc, castleLocs, minDistance) {
			continue
		}

		idx := len(placed)
		color := dungeonColors[idx%len(dungeonColors)]
		difficulty := randomDungeonDifficulty(rng)
		var restricted []*domain.Card
		if treasureCursor < len(treasurePool) {
			count := min(2+rng.Intn(2), len(treasurePool)-treasureCursor)
			restricted = append([]*domain.Card(nil), treasurePool[treasureCursor:treasureCursor+count]...)
			treasureCursor += count
		}
		dungeon := domain.GenerateDungeon(domain.DungeonGenOptions{
			Name:            dungeonName(idx),
			Difficulty:      difficulty,
			Color:           color,
			Theme:           domain.DungeonTheme(idx % 3),
			RestrictedCards: restricted,
			NumGoldChests:   2,
			EnemyPool:       domain.DungeonEnemyPool(color, difficulty),
			DiceCardPool:    diceCardPool,
			Seed:            seed + int64(idx),
		})
		dungeon.MapTile = loc
		cityName, dir := l.nearestCityAndDirection(loc)
		domain.PopulateDungeonClues(dungeon, cityName, dir)

		tile := l.Tile(loc)
		tile.suppressTerrainDecorations()
		tile.IsDungeon = true
		tile.Dungeon = dungeon
		if dungeonSprites != nil {
			addDungeonSprites(tile, dungeonSprites, deterministicIndex(l.GenerationSeed, loc.X, loc.Y, len(dungeonSpriteCoords)))
		}

		l.Dungeons = append(l.Dungeons, dungeon)
		placed = append(placed, loc)
	}
}

func randomDungeonDifficulty(rng *rand.Rand) domain.DungeonDifficulty {
	roll := rng.Intn(100)
	switch {
	case roll < 45:
		return domain.DungeonDifficultyEasy
	case roll < 80:
		return domain.DungeonDifficultyMedium
	default:
		return domain.DungeonDifficultyHard
	}
}

// addDungeonSprites adds a dungeon entrance shadow and building sprite to tile.
func addDungeonSprites(tile *Tile, sheet [][]*ebiten.Image, idx int) {
	coord := dungeonSpriteCoords[idx%len(dungeonSpriteCoords)]
	row, col := coord[0], coord[1]
	tile.AddCitySprite(sheet[row+1][col])
	tile.AddCitySprite(sheet[row][col])
}

func (l *Level) nearestCityAndDirection(loc image.Point) (string, string) {
	targetPx := l.tileCenterPixel(loc)
	bestName := ""
	bestDist := math.MaxFloat64
	var bestPx image.Point

	for y := 0; y < l.H; y++ {
		for x := 0; x < l.W; x++ {
			t := l.Tiles[y][x]
			if t == nil || !t.IsCity() || t.City.Name == "" {
				continue
			}
			cityPx := l.tileCenterPixel(image.Pt(x, y))
			dist := math.Hypot(float64(targetPx.X-cityPx.X), float64(targetPx.Y-cityPx.Y))
			if dist < bestDist {
				bestDist = dist
				bestName = t.City.Name
				bestPx = cityPx
			}
		}
	}
	if bestName == "" {
		return "", ""
	}
	return bestName, compassDirection(bestPx, targetPx)
}

func (l *Level) tileCenterPixel(loc image.Point) image.Point {
	if l.TileWidth > 0 && l.TileHeight > 0 {
		return l.TileToPixel(loc)
	}
	return image.Pt(loc.X*206, loc.Y*51)
}

func compassDirection(from, to image.Point) string {
	dx := float64(to.X - from.X)
	dy := float64(to.Y - from.Y)
	if dx == 0 && dy == 0 {
		return "Near"
	}
	angle := math.Atan2(dy, dx) * 180 / math.Pi
	if angle < 0 {
		angle += 360
	}
	dirs := [8]string{"East", "Southeast", "South", "Southwest", "West", "Northwest", "North", "Northeast"}
	sector := int(math.Floor((angle+22.5)/45.0)) % 8
	return dirs[sector]
}

func (l *Level) dungeonCandidateTiles() []image.Point {
	var out []image.Point
	for y := 0; y < l.H; y++ {
		for x := 0; x < l.W; x++ {
			t := l.Tiles[y][x]
			if t == nil {
				continue
			}
			if t.IsCity() || t.IsRoad() {
				continue
			}
			switch t.TerrainType {
			case TerrainPlains, TerrainForest, TerrainMountains:
				out = append(out, image.Point{X: x, Y: y})
			}
		}
	}
	return out
}

func (l *Level) dungeonTileLocations() []image.Point {
	locations := make([]image.Point, 0, len(l.Dungeons))
	for _, dungeon := range l.Dungeons {
		if dungeon != nil {
			locations = append(locations, dungeon.MapTile)
		}
	}
	return locations
}

func (l *Level) cityTileLocations() []image.Point {
	var out []image.Point
	for y := 0; y < l.H; y++ {
		for x := 0; x < l.W; x++ {
			if l.Tiles[y][x] != nil && l.Tiles[y][x].IsCity() {
				out = append(out, image.Point{X: x, Y: y})
			}
		}
	}
	return out
}

func farFrom(p image.Point, others []image.Point, minDistance int) bool {
	for _, o := range others {
		if absInt(p.X-o.X)+absInt(p.Y-o.Y) <= minDistance {
			return false
		}
	}
	return true
}

func dungeonName(idx int) string {
	names := domain.WorldCfg.Dungeons.Names
	return names[idx%len(names)]
}

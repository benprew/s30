package screens

import (
	"fmt"
	"image"
	"math"
	"math/rand"

	gameaudio "github.com/benprew/s30/game/audio"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui"
	"github.com/benprew/s30/game/ui/screenui"
	"github.com/benprew/s30/game/world"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

type LevelScreen struct {
	Level *world.Level
}

func NewLevelScreen(level *world.Level) *LevelScreen {
	return &LevelScreen{
		Level: level,
	}
}

func (s *LevelScreen) IsFramed() bool {
	return true
}

func (s *LevelScreen) IsOverlay() bool { return false }

func (s *LevelScreen) Draw(screen *ebiten.Image, W, H int, scale float64) {
	s.Level.Draw(screen, scale)
}

func (s *LevelScreen) worldInput(pressed func(ebiten.Key) bool, pointerDown bool, pointer image.Point) world.Input {
	input := world.Input{ResetManualOffset: pressed(ebiten.KeySpace)}
	for _, keys := range [...]struct {
		arrow, move, pan ebiten.Key
		dir              int
	}{
		{ebiten.KeyLeft, ebiten.KeyA, ebiten.KeyJ, domain.DirLeft},
		{ebiten.KeyRight, ebiten.KeyD, ebiten.KeyL, domain.DirRight},
		{ebiten.KeyDown, ebiten.KeyS, ebiten.KeyK, domain.DirDown},
		{ebiten.KeyUp, ebiten.KeyW, ebiten.KeyI, domain.DirUp},
	} {
		if pressed(keys.arrow) || pressed(keys.move) {
			input.MoveDirBits |= keys.dir
		}
		if pressed(keys.pan) {
			input.PanDirBits |= keys.dir
		}
	}
	if pointerDown {
		input.MoveDirBits |= pointerMoveDirection(pointer, s.Level.PlayerScreenPosition())
	}
	return input
}

func pointerMoveDirection(position, playerScreenPos image.Point) int {
	delta := position.Sub(playerScreenPos)
	const moveThreshold = 50
	direction := 0
	if delta.X > moveThreshold {
		direction |= domain.DirRight
	}
	if delta.X < -moveThreshold {
		direction |= domain.DirLeft
	}
	if delta.Y > moveThreshold {
		direction |= domain.DirDown
	}
	if delta.Y < -moveThreshold {
		direction |= domain.DirUp
	}
	return direction
}

func (s *LevelScreen) Update(W, H int, scale float64) (screenui.ScreenName, screenui.Screen, error) {
	input := s.worldInput(ebiten.IsKeyPressed, ui.Pressed(), ui.Position())
	return s.update(input, inpututil.IsKeyJustPressed(ebiten.KeyN))
}

func (s *LevelScreen) update(input world.Input, spawnEnemies bool) (screenui.ScreenName, screenui.Screen, error) {
	prevTile := s.Level.CharacterTile()
	if err := s.Level.UpdateWorld(input); err != nil {
		return screenui.WorldScr, nil, err
	}

	currentTile := s.Level.CharacterTile()
	tile := s.Level.Tile(currentTile)

	if am := gameaudio.Get(); am != nil && currentTile != (image.Point{X: -1, Y: -1}) {
		if tile != nil {
			terrainColor := gameaudio.TerrainTypeToColor(tile.TerrainType)

			if prevTile != currentTile {
				am.PlayFootstep(terrainColor)
				switch rand.Intn(8) {
				case 0:
					am.PlayBird(terrainColor)
				case 1:
					am.PlayLandAmbience(terrainColor)
				}
			}
		}
	}

	if currentTile != (image.Point{X: -1, Y: -1}) {
		if tile != nil {
			if tile.IsCity() && prevTile != currentTile {
				if am := gameaudio.Get(); am != nil {
					am.PlayBGM(gameaudio.CastleBGMForColor(domain.ColorMaskToString(tile.City.AmuletColor)))
				}
				if rewards := s.Level.Player.RedeemFulfilledQuestsWithDungeons(tile.City, s.Level.Dungeons, currentTile); len(rewards) > 0 {
					if am := gameaudio.Get(); am != nil {
						am.PlaySFX(questRewardSound(rewards))
					}
					return screenui.QuestRewardScr, NewQuestRewardScreen(rewards, tile.City, s.Level.Player, s.Level), nil
				}
				return screenui.CityScr, NewCityScreen(tile.City, s.Level.Player, s.Level), nil
			}
			if tile.IsDungeon && tile.Dungeon != nil && tile.Dungeon.IsVisibleOnOverworld() && prevTile != currentTile {
				return screenui.DungeonEntryScr, NewDungeonEntryScreen(tile.Dungeon, s.Level.Player, s.Level), nil
			}
			if tile.IsCastle && tile.Castle != nil && !tile.Castle.Defeated && prevTile != currentTile {
				dungeon, err := s.Level.NewCastleDungeon(tile.Castle)
				if err != nil {
					return screenui.WorldScr, nil, err
				}
				if am := gameaudio.Get(); am != nil {
					am.PlayBGM(gameaudio.CastleBGMForColor(domain.ColorMaskToString(tile.Castle.Color)))
				}
				return screenui.DungeonEntryScr, NewDungeonEntryScreen(dungeon, s.Level.Player, s.Level), nil
			}
		}
	}

	pLoc := s.Level.Player.Loc()
	for i, e := range s.Level.Enemies {
		if e.Engaged {
			continue
		}
		eLoc := e.Loc()

		pCenterX := float64(pLoc.X)
		pCenterY := float64(pLoc.Y)
		eCenterX := float64(eLoc.X)
		eCenterY := float64(eLoc.Y)

		dx := pCenterX - eCenterX
		dy := pCenterY - eCenterY
		dist := math.Hypot(dx, dy)

		if dist <= 20.0 {
			s.Level.SetEncounter(i)
			return screenui.DuelAnteScr, nil, nil
		}
	}

	if spawnEnemies {
		if err := s.Level.SpawnEnemies(5); err != nil {
			return screenui.WorldScr, nil, fmt.Errorf("failed to spawn additional enemies: %s", err)
		}
	}

	return screenui.WorldScr, nil, nil
}

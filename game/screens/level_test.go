package screens

import (
	"image"
	"testing"

	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui/screenui"
	"github.com/benprew/s30/game/world"
	"github.com/hajimehoshi/ebiten/v2"
)

func TestLevelMovementIntoDuelRange(t *testing.T) {
	level := &world.Level{
		W: 1, H: 1, TileWidth: 200, TileHeight: 100,
		Tiles:   [][]*world.Tile{{{TerrainType: world.TerrainPlains}}},
		Player:  &domain.Player{Food: 1},
		Enemies: []domain.Enemy{{}},
	}
	level.Player.SetLoc(image.Pt(50, 25))
	level.Player.MoveSpeed = 1
	level.Enemies[0].SetLoc(image.Pt(71, 25))
	screen := NewLevelScreen(level)

	next, _, err := screen.update(world.Input{}, false)
	if err != nil || next != screenui.WorldScr || level.EncounterPending() {
		t.Fatalf("outside duel range: screen = %v, pending = %v, err = %v", next, level.EncounterPending(), err)
	}
	next, _, err = screen.update(world.Input{MoveDirBits: domain.DirRight}, false)
	if err != nil || next != screenui.DuelAnteScr || !level.EncounterPending() {
		t.Fatalf("inside duel range: screen = %v, pending = %v, err = %v", next, level.EncounterPending(), err)
	}
}

func TestLevelKeyboardInput(t *testing.T) {
	screen := NewLevelScreen(&world.Level{})
	for _, tc := range []struct {
		key  ebiten.Key
		want world.Input
	}{
		{ebiten.KeyLeft, world.Input{MoveDirBits: domain.DirLeft}},
		{ebiten.KeyRight, world.Input{MoveDirBits: domain.DirRight}},
		{ebiten.KeyDown, world.Input{MoveDirBits: domain.DirDown}},
		{ebiten.KeyUp, world.Input{MoveDirBits: domain.DirUp}},
		{ebiten.KeyA, world.Input{MoveDirBits: domain.DirLeft}},
		{ebiten.KeyD, world.Input{MoveDirBits: domain.DirRight}},
		{ebiten.KeyS, world.Input{MoveDirBits: domain.DirDown}},
		{ebiten.KeyW, world.Input{MoveDirBits: domain.DirUp}},
		{ebiten.KeyJ, world.Input{PanDirBits: domain.DirLeft}},
		{ebiten.KeyL, world.Input{PanDirBits: domain.DirRight}},
		{ebiten.KeyK, world.Input{PanDirBits: domain.DirDown}},
		{ebiten.KeyI, world.Input{PanDirBits: domain.DirUp}},
		{ebiten.KeySpace, world.Input{ResetManualOffset: true}},
	} {
		pressed := func(key ebiten.Key) bool { return key == tc.key }
		if got := screen.worldInput(pressed, false, image.Point{}); got != tc.want {
			t.Errorf("key %v: got %+v, want %+v", tc.key, got, tc.want)
		}
	}
}

func TestLevelPointerInputNearSouthernEdge(t *testing.T) {
	level := &world.Level{
		W: 47, H: 63, TileWidth: 206, TileHeight: 102,
		Viewport: world.Viewport{X: 100, Y: 75, Width: 820, Height: 425},
		Player:   &domain.Player{},
	}
	level.Player.SetLoc(image.Pt(1000, 3086))
	screen := NewLevelScreen(level)
	player := image.Pt(510, 373)
	noKeys := func(ebiten.Key) bool { return false }
	for _, tc := range []struct {
		pointer image.Point
		want    int
	}{
		{player, 0},
		{player.Add(image.Pt(-50, 50)), 0},
		{player.Add(image.Pt(51, 0)), domain.DirRight},
		{player.Add(image.Pt(-51, -51)), domain.DirLeft | domain.DirUp},
		{level.Viewport.Center(), domain.DirUp},
	} {
		if got := screen.worldInput(noKeys, true, tc.pointer); got != (world.Input{MoveDirBits: tc.want}) {
			t.Errorf("pointer %v: got %+v, want movement %d", tc.pointer, got, tc.want)
		}
	}
	pressed := func(key ebiten.Key) bool { return key == ebiten.KeyA || key == ebiten.KeyK }
	want := world.Input{MoveDirBits: domain.DirLeft | domain.DirDown, PanDirBits: domain.DirDown}
	if got := screen.worldInput(pressed, true, player.Add(image.Pt(0, 51))); got != want {
		t.Errorf("combined input = %+v, want %+v", got, want)
	}
}

package screens

import (
	"fmt"
	"image"
	"image/color"
	"math/rand"

	"github.com/benprew/s30/assets"
	gameaudio "github.com/benprew/s30/game/audio"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/timing"
	"github.com/benprew/s30/game/ui"
	"github.com/benprew/s30/game/ui/elements"
	"github.com/benprew/s30/game/ui/fonts"
	"github.com/benprew/s30/game/ui/imageutil"
	"github.com/benprew/s30/game/ui/screenui"
	"github.com/benprew/s30/game/world"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Dungeon sprite-sheet layout. Sheets are 12 columns × N rows (N = 4 for dungeons,
// 5 for castles) of 64×64 cells. The floor diamond sits in the lower half of each cell,
// with back walls extending upward and front low walls framing the lower rim:
//
//	rows 0 & 2, cols 0..3 / 4..7 → floor + back wall variants (bit 1 = NE wall, bit 2 = NW wall)
//	rows 1 & 3, cols 1..3 / 5..7 → front low wall overlays (bit 1 = SE wall, bit 2 = SW wall)
//	row 0 col 8                  → treasure chest overlay
//	row 0 col 9                  → scroll / trivia overlay
//	row 0 col 10                 → dice overlay
//	row 1 col 8                  → solid pillar fill between revealed corridors
const (
	dungeonSheetCols    = 12
	dungeonCellPixels   = 64
	dungeonTileW        = 64 // diamond width in screen pixels
	dungeonTileH        = 32 // diamond height in screen pixels
	dungeonCellTreasure = 8
	dungeonCellScroll   = 9
	dungeonCellDice     = 10
	dungeonCellWall     = 8
	dungeonBossRow      = 4
	dungeonAmbientTicks = 30 * timing.UpdatesPerSecond
)

// dungeonCharScale shrinks the 248×174 walking-sprite cells down to fit on a
// 64-wide diamond. Tuned by eye against dungeon_ex.png.
const dungeonCharScale = 0.6

// charAnchor{X,Y} is the figure's feet position within a 248×174 walking
// sheet cell. Measured from the non-transparent bbox in Ego_F.spr.png across
// frames: figure body sits at roughly x=99..120, y=45..102 with ~70 px of
// whitespace below. Anchoring at the feet pins the character to the floor
// diamond instead of leaving it floating above.
const (
	charAnchorX = 110.0
	charAnchorY = 80.0
)

type characterFrames struct {
	sprite [][]*ebiten.Image
	shadow [][]*ebiten.Image
}

type DungeonScreen struct {
	Player        *domain.Player
	Level         *world.Level
	background    *ebiten.Image
	sheet         [][]*ebiten.Image
	playerFrames  characterFrames
	enemyFrames   map[*domain.Character]characterFrames
	enemyFallback *ebiten.Image
	gridLeft      int
	gridTop       int
	overlayActive bool
	overlayTile   image.Point
	overlayBtns   []*elements.Button
	overlayTitle  string
	overlayBody   string
	ambientTicks  int
}

func NewDungeonScreen(player *domain.Player, level *world.Level) *DungeonScreen {
	s := &DungeonScreen{
		Player:     player,
		Level:      level,
		background: loadDungeonBackground(),
	}

	s.enemyFrames = make(map[*domain.Character]characterFrames)
	s.enemyFallback = makeColorTile(color.RGBA{R: 200, G: 60, B: 60, A: 255}, dungeonCellPixels-24)

	if st := player.DungeonState; st != nil && st.CurrentDungeon != nil {
		s.sheet = loadDungeonSheet(st.CurrentDungeon)
		W := st.CurrentDungeon.Width()
		H := st.CurrentDungeon.Height()
		// Iso bounding box of the full sprite footprint (cells overlap).
		totalW := (W+H-2)*dungeonTileW/2 + dungeonCellPixels
		totalH := (W+H-2)*dungeonTileH/2 + dungeonCellPixels
		s.gridLeft = (1024-totalW)/2 + (H-1)*dungeonTileW/2
		s.gridTop = (768 - totalH) / 2

		s.cacheEnemySprites(st.CurrentDungeon)
	}

	s.playerFrames = scaleCharacterFrames(player.WalkingSprite, player.ShadowSprite, dungeonCharScale)
	return s
}

// cacheEnemySprites pre-scales each unique enemy character's walking sheet so
// Draw() never resizes images per frame.
func (s *DungeonScreen) cacheEnemySprites(d *domain.Dungeon) {
	for y := 0; y < d.Height(); y++ {
		for x := 0; x < d.Width(); x++ {
			tile := &d.Grid[y][x]
			if tile.Type != domain.DungeonTileEnemy || tile.Enemy == nil {
				continue
			}
			if _, ok := s.enemyFrames[tile.Enemy]; ok {
				continue
			}
			if tile.Enemy.WalkingSprite == nil {
				_ = tile.Enemy.LoadImages()
			}
			s.enemyFrames[tile.Enemy] = scaleCharacterFrames(
				tile.Enemy.WalkingSprite, tile.Enemy.ShadowSprite, dungeonCharScale,
			)
		}
	}
}

// scaleCharacterFrames returns scaled-down copies of an [direction][frame]
// sprite sheet plus its matching shadow sheet. Either sheet may be nil.
func scaleCharacterFrames(sprite, shadow [][]*ebiten.Image, scale float64) characterFrames {
	return characterFrames{
		sprite: scaleSheet(sprite, scale),
		shadow: scaleSheet(shadow, scale),
	}
}

func scaleSheet(sheet [][]*ebiten.Image, scale float64) [][]*ebiten.Image {
	if sheet == nil {
		return nil
	}
	out := make([][]*ebiten.Image, len(sheet))
	for i, row := range sheet {
		out[i] = make([]*ebiten.Image, len(row))
		for j, src := range row {
			if src == nil {
				continue
			}
			b := src.Bounds()
			w := int(float64(b.Dx())*scale + 0.5)
			h := int(float64(b.Dy())*scale + 0.5)
			if w <= 0 || h <= 0 {
				continue
			}
			dst := ebiten.NewImage(w, h)
			opts := &ebiten.DrawImageOptions{}
			opts.GeoM.Scale(scale, scale)
			dst.DrawImage(src, opts)
			out[i][j] = dst
		}
	}
	return out
}

func (s *DungeonScreen) IsFramed() bool { return false }

func (s *DungeonScreen) IsOverlay() bool { return false }

func (s *DungeonScreen) dungeonState() *domain.DungeonState {
	return s.Player.DungeonState
}

func (s *DungeonScreen) Update(W, H int, scale float64) (screenui.ScreenName, screenui.Screen, error) {
	st := s.dungeonState()
	if st == nil || st.CurrentDungeon == nil {
		return screenui.WorldScr, nil, nil
	}
	s.ambientTicks++
	if s.ambientTicks%dungeonAmbientTicks == 0 && rand.Intn(3) == 0 {
		if am := gameaudio.Get(); am != nil {
			am.PlayDungeonAmbience()
		}
	}

	if s.overlayActive {
		return s.updateOverlay(W, H, scale)
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) || ui.Click(dungeonExitBounds(W)) {
		return s.exitDungeon(), nil, nil
	}

	dx, dy := 0, 0
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyUp), inpututil.IsKeyJustPressed(ebiten.KeyW):
		dy = -1
		s.Player.Direction = domain.DirectionUpRight
	case inpututil.IsKeyJustPressed(ebiten.KeyDown), inpututil.IsKeyJustPressed(ebiten.KeyS):
		dy = 1
		s.Player.Direction = domain.DirectionDownLeft
	case inpututil.IsKeyJustPressed(ebiten.KeyLeft), inpututil.IsKeyJustPressed(ebiten.KeyA):
		dx = -1
		s.Player.Direction = domain.DirectionUpLeft
	case inpututil.IsKeyJustPressed(ebiten.KeyRight), inpututil.IsKeyJustPressed(ebiten.KeyD):
		dx = 1
		s.Player.Direction = domain.DirectionDownRight
	}
	if dx == 0 && dy == 0 {
		sx, sy := s.tileScreenPos(st.Position.X, st.Position.Y)
		origin := image.Pt(sx+dungeonCellPixels/2, sy+40)
		dx, dy = dungeonPointerDirection(ui.Position(), origin, ui.Click(image.Rect(0, 0, W, H)))
		s.Player.Direction = dungeonFacing(dx, dy, s.Player.Direction)
	}

	if dx == 0 && dy == 0 {
		return screenui.DungeonScr, nil, nil
	}

	target := image.Point{X: st.Position.X + dx, Y: st.Position.Y + dy}
	dungeon := st.CurrentDungeon
	tile := dungeon.Tile(target)
	if tile == nil || !tile.IsWalkable() {
		return screenui.DungeonScr, nil, nil
	}

	st.Position = target
	s.Player.Frame = (s.Player.Frame + 1) % domain.SpriteCols
	tile.Visited = true
	dungeon.RevealFrom(target)

	if tile.Type == domain.DungeonTileEnemy && tile.Enemy != nil {
		return s.startDungeonDuel(tile)
	}

	if tile.Type == domain.DungeonTileTreasure && tile.Reward != nil {
		s.openTreasureOverlay(target)
	}

	if tile.Type == domain.DungeonTileDice && tile.Dice != nil {
		s.openDiceOverlay(target)
	}
	return screenui.DungeonScr, nil, nil
}

// startDungeonDuel begins a duel against the rogue on `tile`. Dungeon duels are
// immediate: there is no ante screen and no bribe option.
func (s *DungeonScreen) startDungeonDuel(tile *domain.DungeonTile) (screenui.ScreenName, screenui.Screen, error) {
	if am := gameaudio.Get(); am != nil {
		am.PlaySFX(gameaudio.EnemySFXForName(tile.Enemy.Name))
	}
	enemy := domain.NewEnemyFromCharacter(tile.Enemy)
	duel := NewDungeonDuelScreen(s.Player, &enemy, s.Level, s.dungeonState(), tile)
	return screenui.DuelScr, duel, nil
}

func (s *DungeonScreen) exitDungeon() screenui.ScreenName {
	dungeon := s.Player.DungeonState.CurrentDungeon
	s.Player.ExitDungeon()
	if dungeon.IsCastle() {
		s.Level.ClearPendingCastle()
	}
	return screenui.WorldScr
}

func (s *DungeonScreen) openTreasureOverlay(p image.Point) {
	st := s.dungeonState()
	s.overlayActive = true
	s.overlayTile = p
	s.overlayTitle = "Treasure!"
	s.overlayBody = rewardDescriptionText(st.CurrentDungeon.Tile(p).Reward)
	s.overlayBtns = makeOverlayButtons("Take", "Leave")
}

// openDiceOverlay applies the dice tile at p immediately (a dice roll cannot be
// refused) and shows an informational overlay describing the result.
func (s *DungeonScreen) openDiceOverlay(p image.Point) {
	st := s.dungeonState()
	desc := st.ApplyDice(st.CurrentDungeon.Tile(p), s.Player)
	if desc == "" {
		return
	}
	s.overlayActive = true
	s.overlayTile = p
	s.overlayTitle = "The Dice are Cast!"
	s.overlayBody = desc
	s.overlayBtns = []*elements.Button{makeOverlayButton("Continue", buttonIDLeave, 512)}
}

func (s *DungeonScreen) updateOverlay(W, H int, scale float64) (screenui.ScreenName, screenui.Screen, error) {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		s.closeOverlay()
		return screenui.DungeonScr, nil, nil
	}

	opts := &ebiten.DrawImageOptions{}
	for _, b := range s.overlayBtns {
		b.Update(opts, scale, W, H)
		if !b.IsClicked() {
			continue
		}
		if b.ID == "take" {
			s.collectCurrentReward()
		}
		s.closeOverlay()
		return screenui.DungeonScr, nil, nil
	}
	return screenui.DungeonScr, nil, nil
}

func (s *DungeonScreen) collectCurrentReward() {
	st := s.dungeonState()
	if st == nil {
		return
	}
	st.CollectReward(st.CurrentDungeon.Tile(s.overlayTile), s.Player)
}

func (s *DungeonScreen) closeOverlay() {
	s.overlayActive = false
	s.overlayBtns = nil
	s.overlayTitle = ""
	s.overlayBody = ""
}

func (s *DungeonScreen) Draw(screen *ebiten.Image, W, H int, scale float64) {
	screen.DrawImage(s.background, &ebiten.DrawImageOptions{})

	st := s.dungeonState()
	if st == nil || st.CurrentDungeon == nil {
		return
	}
	dungeon := st.CurrentDungeon

	// Painter's order: iterate diagonals so back tiles draw before front tiles,
	// and the player draws on top of its own tile but behind tiles in front.
	dw, dh := dungeon.Width(), dungeon.Height()
	for sum := 0; sum <= dw+dh-2; sum++ {
		for gy := 0; gy <= sum; gy++ {
			gx := sum - gy
			if gx < 0 || gx >= dw || gy >= dh {
				continue
			}
			s.drawTile(screen, dungeon, gx, gy, &dungeon.Grid[gy][gx])
			if st.Position.X == gx && st.Position.Y == gy {
				s.drawCharacter(screen, st.Position, s.playerFrames, s.Player.Direction, s.Player.Frame)
			}
		}
	}

	s.drawHUD(screen, dungeon, W, scale)

	if s.overlayActive {
		s.drawOverlay(screen, scale)
	}
}

func loadDungeonBackground() *ebiten.Image {
	background, err := imageutil.LoadAssetImage(assets.PathDungeonBackground)
	if err != nil {
		panic(fmt.Sprintf("dungeon background load: %v", err))
	}
	return imageutil.ScaleImage(background, 1.6)
}

func (s *DungeonScreen) drawTile(screen *ebiten.Image, dungeon *domain.Dungeon, x, y int, tile *domain.DungeonTile) {
	sx, sy := s.tileScreenPos(x, y)
	opts := &ebiten.DrawImageOptions{}
	opts.GeoM.Translate(float64(sx), float64(sy))

	if tile.Type == domain.DungeonTileWall {
		if shouldDrawWallPillar(dungeon, x, y) {
			if pillar := s.cell(1, dungeonCellWall); pillar != nil {
				screen.DrawImage(pillar, opts)
			}
		}
		return
	}

	if !tile.Seen {
		return
	}

	bRow, bCol := backWallCell(dungeon, x, y)
	if base := s.cell(bRow, bCol); base != nil {
		screen.DrawImage(base, opts)
	}
	if fRow, fCol, ok := frontWallCell(dungeon, x, y); ok {
		if front := s.cell(fRow, fCol); front != nil {
			screen.DrawImage(front, opts)
		}
	}
	if overlay := s.objectSpriteFor(tile); overlay != nil {
		screen.DrawImage(overlay, opts)
	}
	if tile.Type == domain.DungeonTileEntrance {
		exitLbl := elements.NewText(13, "Exit", sx, sy+30)
		exitLbl.Color = color.White
		exitLbl.HAlign = elements.AlignCenter
		exitLbl.BoundsW = dungeonCellPixels
		exitLbl.Draw(screen, &ebiten.DrawImageOptions{}, 1.0)
	}

	if tile.Type == domain.DungeonTileEnemy {
		p := image.Point{X: x, Y: y}
		if tile.Boss {
			s.drawBoss(screen, p)
		} else {
			s.drawEnemy(screen, p, tile.Enemy)
		}
	}
}

func (s *DungeonScreen) drawBoss(screen *ebiten.Image, p image.Point) {
	st := s.dungeonState()
	if st == nil || st.CurrentDungeon == nil {
		return
	}
	sprite := s.cell(dungeonBossRow, bossSpriteColumn(st.CurrentDungeon, p))
	if sprite == nil {
		return
	}
	sx, sy := s.tileScreenPos(p.X, p.Y)
	opts := &ebiten.DrawImageOptions{}
	opts.GeoM.Translate(float64(sx), float64(sy))
	screen.DrawImage(sprite, opts)
}

// bossSpriteColumn maps the sole corridor adjoining a boss dead end to the
// wizard sprite that faces that corridor: down, left, right, then up.
func bossSpriteColumn(d *domain.Dungeon, p image.Point) int {
	directions := []struct {
		delta image.Point
		col   int
	}{
		{image.Pt(0, 1), 1},
		{image.Pt(-1, 0), 2},
		{image.Pt(1, 0), 3},
		{image.Pt(0, -1), 4},
	}
	for _, direction := range directions {
		tile := d.Tile(p.Add(direction.delta))
		if tile != nil && tile.Type != domain.DungeonTileWall {
			return direction.col
		}
	}
	return 1
}

// tileScreenPos returns the on-screen top-left of the 64×64 sprite cell that
// renders dungeon tile (x, y). Cells overlap in iso layout; the diamond floor
// itself sits in the lower portion of the cell.
func (s *DungeonScreen) tileScreenPos(x, y int) (int, int) {
	return s.gridLeft + (x-y)*dungeonTileW/2, s.gridTop + (x+y)*dungeonTileH/2
}

func isDungeonWalkable(d *domain.Dungeon, x, y int) bool {
	if d == nil {
		return false
	}
	t := d.Tile(image.Pt(x, y))
	return t != nil && t.IsWalkable()
}

// backWallMask returns bit 1 when the NE tile (x, y-1) is solid and bit 2 when the NW tile (x-1, y) is solid.
func backWallMask(d *domain.Dungeon, x, y int) int {
	mask := 0
	if !isDungeonWalkable(d, x, y-1) {
		mask |= 1
	}
	if !isDungeonWalkable(d, x-1, y) {
		mask |= 2
	}
	return mask
}

// frontWallMask returns bit 1 when the SE tile (x+1, y) is solid and bit 2 when the SW tile (x, y+1) is solid.
func frontWallMask(d *domain.Dungeon, x, y int) int {
	mask := 0
	if !isDungeonWalkable(d, x+1, y) {
		mask |= 1
	}
	if !isDungeonWalkable(d, x, y+1) {
		mask |= 2
	}
	return mask
}

// backWallCell maps (x, y) to one of the four decorated floor+back-wall sprite variants.
func backWallCell(d *domain.Dungeon, x, y int) (int, int) {
	mask := backWallMask(d, x, y)
	variant := (x*7 + y*13) & 3
	row := 0
	if variant >= 2 {
		row = 2
	}
	col := mask
	if variant&1 == 1 {
		col += 4
	}
	return row, col
}

// frontWallCell maps (x, y) to the front low-wall overlay cell, or ok=false if neither front edge borders a wall.
func frontWallCell(d *domain.Dungeon, x, y int) (int, int, bool) {
	mask := frontWallMask(d, x, y)
	if mask == 0 {
		return 0, 0, false
	}
	col := mask
	if (x+y)&1 == 1 {
		col += 4
	}
	row := 1
	if (x*3+y*5)&1 == 1 {
		row = 3
	}
	return row, col, true
}

// shouldDrawWallPillar reports whether a solid wall tile sits between two or more revealed walkable corridors.
func shouldDrawWallPillar(d *domain.Dungeon, x, y int) bool {
	if d == nil {
		return false
	}
	t := d.Tile(image.Pt(x, y))
	if t == nil || t.Type != domain.DungeonTileWall {
		return false
	}
	revealedNeighbors := 0
	for _, dir := range [4]image.Point{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
		n := d.Tile(image.Pt(x+dir.X, y+dir.Y))
		if n != nil && n.Seen && n.IsWalkable() {
			revealedNeighbors++
		}
	}
	return revealedNeighbors >= 2
}

// objectSpriteFor returns the item overlay sprite (chest, scroll, or dice) for tile, if any.
func (s *DungeonScreen) objectSpriteFor(tile *domain.DungeonTile) *ebiten.Image {
	if s.sheet == nil {
		return nil
	}
	switch tile.Type {
	case domain.DungeonTileTreasure:
		return s.cell(0, dungeonCellTreasure)
	case domain.DungeonTileScroll:
		return s.cell(0, dungeonCellScroll)
	case domain.DungeonTileDice:
		return s.cell(0, dungeonCellDice)
	default:
		return nil
	}
}

func (s *DungeonScreen) cell(row, col int) *ebiten.Image {
	if row < 0 || row >= len(s.sheet) {
		return nil
	}
	if col < 0 || col >= len(s.sheet[row]) {
		return nil
	}
	return s.sheet[row][col]
}

// drawCharacter renders a walking-sprite character on the diamond floor of
// tile p. The floor diamond center sits at (32, 40) within each 64×64 cell;
// the character's feet line up with that point.
func (s *DungeonScreen) drawCharacter(screen *ebiten.Image, p image.Point, frames characterFrames, dir, frame int) {
	sprite := frameAt(frames.sprite, dir, frame)
	if sprite == nil {
		return
	}
	shadow := frameAt(frames.shadow, dir, frame)

	sx, sy := s.tileScreenPos(p.X, p.Y)
	cx := float64(sx + dungeonCellPixels/2)
	cy := float64(sy + 40)

	opts := &ebiten.DrawImageOptions{}
	opts.GeoM.Translate(-charAnchorX*dungeonCharScale, -charAnchorY*dungeonCharScale)
	opts.GeoM.Translate(cx, cy)

	if shadow != nil {
		screen.DrawImage(shadow, opts)
	}
	screen.DrawImage(sprite, opts)
}

func frameAt(sheet [][]*ebiten.Image, dir, frame int) *ebiten.Image {
	if dir < 0 || dir >= len(sheet) {
		return nil
	}
	row := sheet[dir]
	if frame < 0 || frame >= len(row) {
		return nil
	}
	return row[frame]
}

// drawEnemy renders an enemy character at tile p, falling back to a flat red
// square when the enemy has no walking sheet (e.g. a dungeon generated without
// an enemy pool).
func (s *DungeonScreen) drawEnemy(screen *ebiten.Image, p image.Point, enemy *domain.Character) {
	if enemy != nil {
		if frames, ok := s.enemyFrames[enemy]; ok {
			s.drawCharacter(screen, p, frames, domain.DirectionDown, 0)
			return
		}
	}
	if s.enemyFallback == nil {
		return
	}
	sx, sy := s.tileScreenPos(p.X, p.Y)
	cx := sx + dungeonCellPixels/2
	cy := sy + 40
	w := s.enemyFallback.Bounds().Dx()
	h := s.enemyFallback.Bounds().Dy()
	opts := &ebiten.DrawImageOptions{}
	opts.GeoM.Translate(float64(cx-w/2), float64(cy-h))
	screen.DrawImage(s.enemyFallback, opts)
}

func (s *DungeonScreen) drawHUD(screen *ebiten.Image, dungeon *domain.Dungeon, W int, scale float64) {
	name := elements.NewText(22, dungeon.Name, 30, 30)
	name.Color = color.White
	name.Draw(screen, &ebiten.DrawImageOptions{}, scale)

	st := s.dungeonState()
	statsText := fmt.Sprintf("Life: %d   Cards collected: %d", st.DungeonLife, len(st.CollectedCards))
	if bonus := s.Player.BonusDuelLife; bonus != 0 {
		statsText += fmt.Sprintf("   Dice life: %+d", bonus)
	}
	if len(s.Player.BonusDuelCards) > 0 {
		statsText += fmt.Sprintf("   Dice card: %s", s.Player.BonusDuelCards[len(s.Player.BonusDuelCards)-1].CardName)
	}
	stats := elements.NewText(18, statsText, 30, 65)
	stats.Color = color.RGBA{R: 220, G: 220, B: 240, A: 255}
	stats.Draw(screen, &ebiten.DrawImageOptions{}, scale)

	hint := elements.NewText(16, "Arrow keys / WASD or tap around your character to move", 30, 728)
	hint.Color = color.RGBA{R: 160, G: 160, B: 180, A: 255}
	hint.Draw(screen, &ebiten.DrawImageOptions{}, scale)
	s.drawExitControl(screen, W)
}

func dungeonExitBounds(W int) image.Rectangle { return image.Rect(W-110, 20, W-20, 64) }

func dungeonPointerDirection(p, origin image.Point, clicked bool) (int, int) {
	if !clicked {
		return 0, 0
	}
	delta := p.Sub(origin)
	const deadZone = 20
	if abs(delta.X) < deadZone && abs(delta.Y) < deadZone {
		return 0, 0
	}

	dxScore := delta.X + 2*delta.Y
	dyScore := 2*delta.Y - delta.X
	if abs(dxScore) > abs(dyScore) || abs(dxScore) == abs(dyScore) && abs(delta.X) > abs(delta.Y) {
		if dxScore < 0 {
			return -1, 0
		}
		return 1, 0
	}
	if dyScore < 0 {
		return 0, -1
	}
	return 0, 1
}

func dungeonFacing(dx, dy, fallback int) int {
	switch {
	case dy < 0:
		return domain.DirectionUpRight
	case dy > 0:
		return domain.DirectionDownLeft
	case dx < 0:
		return domain.DirectionUpLeft
	case dx > 0:
		return domain.DirectionDownRight
	default:
		return fallback
	}
}

func (s *DungeonScreen) drawExitControl(screen *ebiten.Image, W int) {
	exit := dungeonExitBounds(W)
	vector.FillRect(screen, float32(exit.Min.X), float32(exit.Min.Y), float32(exit.Dx()), float32(exit.Dy()), color.RGBA{30, 25, 50, 220}, false)
	button := elements.NewText(18, "Leave", exit.Min.X+18, exit.Min.Y+11)
	button.Draw(screen, &ebiten.DrawImageOptions{}, 1)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func (s *DungeonScreen) drawOverlay(screen *ebiten.Image, scale float64) {
	dim := ebiten.NewImage(1024, 768)
	dim.Fill(color.RGBA{R: 0, G: 0, B: 0, A: 180})
	screen.DrawImage(dim, &ebiten.DrawImageOptions{})

	panelW, panelH := 520, 280
	px := (1024 - panelW) / 2
	py := (768 - panelH) / 2
	panel := ebiten.NewImage(panelW, panelH)
	panel.Fill(color.RGBA{R: 30, G: 25, B: 50, A: 255})
	op := &ebiten.DrawImageOptions{}
	op.GeoM.Translate(float64(px), float64(py))
	screen.DrawImage(panel, op)

	title := elements.NewText(28, s.overlayTitle, px+30, py+30)
	title.Color = color.White
	title.Draw(screen, &ebiten.DrawImageOptions{}, scale)

	body := elements.NewText(20, s.overlayBody, px+30, py+90)
	body.Color = color.RGBA{R: 230, G: 230, B: 240, A: 255}
	body.Draw(screen, &ebiten.DrawImageOptions{}, scale)

	for _, b := range s.overlayBtns {
		b.Draw(screen, &ebiten.DrawImageOptions{}, scale)
	}
}

func rewardDescriptionText(r *domain.DungeonReward) string {
	switch r.Type {
	case domain.DungeonRewardRestrictedCard:
		if r.Card != nil {
			return fmt.Sprintf("A restricted card: %s", r.Card.CardName)
		}
		return "A restricted card."
	case domain.DungeonRewardGoldAmulets:
		if len(r.Amulets) == 0 {
			return fmt.Sprintf("%d gold pieces.", r.Gold)
		}
		return fmt.Sprintf("%d gold and %d amulet(s).", r.Gold, len(r.Amulets))
	}
	return "Something glints in the chest."
}

// loadDungeonSheet returns the dungeon's 12-column interior sprite sheet.
func loadDungeonSheet(d *domain.Dungeon) [][]*ebiten.Image {
	sheetPath := dungeonSheetPathFor(d)
	rows := dungeonSheetRowsFor(d)
	sheet, err := imageutil.LoadAssetSpriteSheet(dungeonSheetCols, rows, sheetPath)
	if err != nil {
		panic(fmt.Sprintf("dungeon sheet load: %v", err))
	}
	return sheet
}

func dungeonSheetPathFor(d *domain.Dungeon) string {
	switch d.Theme {
	case domain.DungeonThemeTwo:
		return assets.PathDungeon2
	case domain.DungeonThemeThree:
		return assets.PathDungeon3
	case domain.DungeonThemeCastle:
		return castleDungeonSheetPathFor(d.Color)
	default:
		return assets.PathDungeon1
	}
}

func castleDungeonSheetPathFor(c domain.ColorMask) string {
	switch c {
	case domain.ColorWhite:
		return assets.PathDungeonW
	case domain.ColorBlue:
		return assets.PathDungeonU
	case domain.ColorBlack:
		return assets.PathDungeonB
	case domain.ColorRed:
		return assets.PathDungeonR
	case domain.ColorGreen:
		return assets.PathDungeonG
	default:
		return assets.PathDungeonW
	}
}

func dungeonSheetRowsFor(d *domain.Dungeon) int {
	if d.Theme == domain.DungeonThemeCastle {
		return 5
	}
	return 4
}

func makeColorTile(c color.Color, size int) *ebiten.Image {
	img := ebiten.NewImage(size, size)
	img.Fill(c)
	return img
}

func makeOverlayButtons(takeText, leaveText string) []*elements.Button {
	btnSprites, err := imageutil.LoadAssetSpriteSheet(3, 1, assets.PathTradbut1)
	if err != nil {
		panic(err)
	}
	font := &text.GoTextFace{Source: fonts.MtgFont, Size: 18}

	takeW, _ := elements.TextButtonSize(takeText, font)
	leaveW, _ := elements.TextButtonSize(leaveText, font)
	totalW := takeW + 20 + leaveW
	startX := 512 - totalW/2

	take := elements.NewButtonFromConfig(elements.ButtonConfig{
		Normal: btnSprites[0][0], Hover: btnSprites[0][1], Pressed: btnSprites[0][2],
		Text: takeText, Font: font, ID: "take",
		X: startX, Y: 460,
	})
	leave := elements.NewButtonFromConfig(elements.ButtonConfig{
		Normal: btnSprites[0][0], Hover: btnSprites[0][1], Pressed: btnSprites[0][2],
		Text: leaveText, Font: font, ID: buttonIDLeave,
		X: startX + takeW + 20, Y: 460,
	})
	return []*elements.Button{take, leave}
}

// makeOverlayButton builds a single overlay button horizontally centered on
// centerX.
func makeOverlayButton(label, id string, centerX int) *elements.Button {
	btnSprites, err := imageutil.LoadAssetSpriteSheet(3, 1, assets.PathTradbut1)
	if err != nil {
		panic(err)
	}
	font := &text.GoTextFace{Source: fonts.MtgFont, Size: 18}
	w, _ := elements.TextButtonSize(label, font)
	return elements.NewButtonFromConfig(elements.ButtonConfig{
		Normal: btnSprites[0][0], Hover: btnSprites[0][1], Pressed: btnSprites[0][2],
		Text: label, Font: font, ID: id,
		X: centerX - w/2, Y: 460,
	})
}

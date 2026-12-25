package game

import (
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"runtime/debug"

	gameaudio "github.com/benprew/s30/game/audio"
	"github.com/benprew/s30/game/bugreport"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/mods"
	"github.com/benprew/s30/game/save"
	"github.com/benprew/s30/game/screens"
	"github.com/benprew/s30/game/screens/minimap"
	"github.com/benprew/s30/game/ui"
	"github.com/benprew/s30/game/ui/screenui"
	"github.com/benprew/s30/game/world"
	"github.com/benprew/s30/logging"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

type Game struct {
	ScreenW, ScreenH     int
	camScale             float64
	camScaleTo           float64
	mousePanX, mousePanY int
	worldFrame           *screens.WorldFrame
	gameMenu             *screens.GameMenuScreen
	currentScreen        screenui.ScreenName
	prevScreen           screenui.ScreenName
	screenMap            map[screenui.ScreenName]screenui.Screen
	player               *domain.Player
	Difficulty           domain.Difficulty
	audio                *gameaudio.AudioManager
	options              Options
}

type lifecycleScreen interface {
	Close()
}

// Options controls optional runtime behavior for a game.
type Options struct {
	Debug            bool
	ShowOpponentHand bool
	Mod              string
}

func clearGameCaches() {
	world.ClearImageCaches()
	screens.ClearImageCaches()
}

func (g *Game) CurrentScreen() screenui.Screen {
	return g.screenMap[g.currentScreen]
}

// navigate switches the active screen. PopScr returns to the previous base
// screen; NoScr and the current name are no-ops. Overlays keep the underlying
// base screen alive until a different non-overlay screen replaces it.
func (g *Game) navigate(name screenui.ScreenName) {
	previous := g.CurrentScreen()
	var suspended screenui.Screen
	if previous != nil && previous.IsOverlay() {
		suspended = g.screenMap[g.prevScreen]
	}

	switch name {
	case screenui.NoScr, g.currentScreen:
		return
	case screenui.PopScr:
		g.currentScreen = g.popTarget()
	default:
		if g.screenMap[name] == nil {
			return
		}
		if previous == nil || !previous.IsOverlay() {
			g.prevScreen = g.currentScreen
		}
		g.currentScreen = name
		if m, ok := g.screenMap[screenui.MiniMapScr].(*minimap.MiniMap); ok {
			switch name {
			case screenui.MiniMapScr:
				m.OpenWorldMap()
			case screenui.DungeonCluesScr:
				m.OpenDungeonClues()
			}
		}
	}

	next := g.CurrentScreen()
	if next == previous {
		return
	}
	if previous != nil && (previous.IsOverlay() || next == nil || !next.IsOverlay()) {
		closeLifecycleScreen(previous)
	}
	if suspended != nil && suspended != next && (next == nil || !next.IsOverlay()) {
		closeLifecycleScreen(suspended)
	}
}

// popTarget is the screen a pop lands on. Overlays are stepped over: an overlay
// opened from another overlay - the game menu opening the map - would otherwise
// pop back onto the menu with nothing drawing the world behind it. When the
// registry cannot answer, the current screen is kept rather than handing the
// draw a nil.
func (g *Game) popTarget() screenui.ScreenName {
	if s := g.screenMap[g.prevScreen]; s != nil && !s.IsOverlay() {
		return g.prevScreen
	}
	if g.screenMap[screenui.WorldScr] != nil {
		return screenui.WorldScr
	}
	return g.currentScreen
}

func closeLifecycleScreen(screen screenui.Screen) {
	if lifecycle, ok := screen.(lifecycleScreen); ok {
		lifecycle.Close()
	}
}

func (g *Game) Level() *world.Level {
	if g == nil || g.screenMap == nil {
		return nil
	}
	if ls, ok := g.screenMap[screenui.WorldScr].(*screens.LevelScreen); ok && ls != nil {
		return ls.Level
	}
	return nil
}

func NewGame() (*Game, error) {
	return NewGameWithOptions(Options{})
}

// NewGameWithOptions creates a game with the requested runtime options.
func NewGameWithOptions(options Options) (*Game, error) {
	applyRuntimeOptions(options)

	scale := 1.0
	screenW := int(1024 * scale)
	screenH := int(768 * scale)

	am := gameaudio.NewAudioManager()

	if options.Mod != "" {
		mod, err := mods.Resolve(options.Mod)
		if err != nil {
			return nil, fmt.Errorf("failed to resolve mod %q: %w", options.Mod, err)
		}
		if err := mods.Activate(mod, mods.ActivateOptions{
			Audio:       am,
			ClearCaches: clearGameCaches,
		}); err != nil {
			return nil, fmt.Errorf("failed to activate mod %q: %w", options.Mod, err)
		}
	} else {
		indexedCardImages, err := domain.IndexEmbeddedCardImages()
		if err != nil {
			return nil, fmt.Errorf("failed to index embedded card images: %w", err)
		}
		if indexedCardImages > 0 {
			fmt.Printf("Indexed %d embedded card images\n", indexedCardImages)
		}
	}

	g := &Game{
		ScreenW:       screenW,
		ScreenH:       screenH,
		camScale:      scale,
		camScaleTo:    1,
		mousePanX:     math.MinInt32,
		mousePanY:     math.MinInt32,
		currentScreen: screenui.StartScr,
		prevScreen:    screenui.StartScr,
		screenMap:     map[screenui.ScreenName]screenui.Screen{},
		Difficulty:    domain.DifficultyEasy,
		audio:         am,
		options:       options,
	}
	g.screenMap[screenui.StartScr] = g.newStartScreen()
	am.PlayBGM(gameaudio.BGMTitle)

	ebiten.SetWindowSize(g.ScreenW, g.ScreenH)
	ebiten.SetWindowClosingHandled(true)
	return g, nil
}

func (g *Game) newStartScreen() *screens.StartScreen {
	s := screens.NewStartScreen()
	s.OnApplyMod = g.ActivateMod
	return s
}

// ActivateMod switches to mod (or Vanilla when mod is nil), reloads all domain
// and asset caches, and rebuilds the start screen so modded art/fonts/music
// appear immediately.
func (g *Game) ActivateMod(mod *mods.Mod) error {
	if err := mods.Activate(mod, mods.ActivateOptions{
		Audio:       g.audio,
		ClearCaches: clearGameCaches,
	}); err != nil {
		return err
	}
	if g.screenMap != nil {
		g.screenMap[screenui.StartScr] = g.newStartScreen()
	}
	if g.currentScreen == screenui.StartScr && g.audio != nil {
		g.audio.PlayBGM(gameaudio.BGMTitle)
	}
	return nil
}

func (g *Game) syncModForSave(savePath string) error {
	header, err := save.ReadSaveHeader(savePath)
	if err != nil {
		return fmt.Errorf("read save header: %w", err)
	}

	active := mods.Active()
	if len(header.Mods) == 0 {
		if active != nil {
			return g.ActivateMod(nil)
		}
		return nil
	}

	want := header.Mods[0]
	if active != nil && active.Manifest.ID == want.ID {
		if want.Version != "" && active.Manifest.Version != want.Version {
			fmt.Printf("mods: save used %s v%s, loading with v%s\n", want.ID, want.Version, active.Manifest.Version)
		}
		return nil
	}

	m, err := mods.FindByID(want.ID)
	if err != nil {
		name := want.Name
		if name == "" {
			name = want.ID
		}
		return fmt.Errorf("this save requires mod %q (%s), which is not installed", name, want.ID)
	}
	if want.Version != "" && m.Manifest.Version != want.Version {
		fmt.Printf("mods: save used %s v%s, loading with v%s\n", want.ID, want.Version, m.Manifest.Version)
	}
	return g.ActivateMod(m)
}

func (g *Game) initWorld(level *world.Level) error {
	if err := applyDebugOptions(level, g.options); err != nil {
		return fmt.Errorf("failed to apply debug options: %w", err)
	}
	m := minimap.NewMiniMap(level)

	wf, err := screens.NewWorldFrame(level.Player)
	if err != nil {
		return fmt.Errorf("failed to create world frame: %w", err)
	}

	g.worldFrame = wf
	g.gameMenu = screens.NewGameMenuScreen(g.SaveGame)
	level.SetViewport(wf.Viewport())
	g.player = level.Player
	g.screenMap[screenui.WorldScr] = screens.NewLevelScreen(level)
	g.screenMap[screenui.MiniMapScr] = m
	g.screenMap[screenui.DungeonCluesScr] = m
	g.screenMap[screenui.QuestScrollScr] = screens.NewQuestScrollScreen(level.Player)
	g.screenMap[screenui.GameMenuScr] = g.gameMenu
	g.screenMap[screenui.LoadGameScr] = screens.NewLoadGameScreen()
	g.screenMap[screenui.DuelAnteScr] = screens.NewDuelAnteScreen()

	domain.EnqueueCardImages(domain.CollectPriorityCards(level.Player))
	g.audio.PlayBGM(gameaudio.BGMCity)

	return nil
}

func (g *Game) loadSave(savePath string) error {
	if err := g.syncModForSave(savePath); err != nil {
		return err
	}
	level, err := save.LoadGame(savePath)
	if err != nil {
		return fmt.Errorf("failed to load save: %w", err)
	}
	if err := level.RebuildSprites(); err != nil {
		return fmt.Errorf("failed to rebuild sprites: %w", err)
	}
	return g.initWorld(level)
}

func (g *Game) handleStartTransition() error {
	startScr := g.screenMap[screenui.StartScr].(*screens.StartScreen)
	if startScr.SelectedSave != "" {
		savePath := startScr.SelectedSave
		startScr.SelectedSave = ""
		return g.loadSave(savePath)
	}

	startTime := time.Now()
	g.Difficulty = startScr.SelectedDifficulty
	player, err := domain.NewPlayer("Player", nil, false, g.Difficulty, startScr.SelectedColor)
	if err != nil {
		return fmt.Errorf("failed to load player sprite: %s", err)
	}
	level, err := world.NewLevel(player)
	if err != nil {
		return fmt.Errorf("failed to create new level: %s", err)
	}
	level.SetIdentity(world.NewGameID(), startScr.SelectedDifficulty, startScr.SelectedColor)
	if err := g.initWorld(level); err != nil {
		return err
	}
	fmt.Printf("New game creation time: %s\n", time.Since(startTime))
	return nil
}

func (g *Game) menuVisible() bool {
	return g.gameMenu != nil && g.player != nil &&
		g.currentScreen != screenui.StartScr &&
		g.currentScreen != screenui.BugReportScr &&
		g.currentScreen != screenui.LoadGameScr
}

func (g *Game) openBugReport() {
	var lvl *world.Level
	if g.screenMap[screenui.WorldScr] != nil {
		lvl = g.Level()
	}
	if g.gameMenu != nil {
		g.gameMenu.Close()
	}
	g.screenMap[screenui.BugReportScr] = screens.NewBugReportScreen(lvl, g.currentScreen, g.CurrentScreen())
	g.navigate(screenui.BugReportScr)
}

func (g *Game) terminate() error {
	if start, ok := g.screenMap[screenui.StartScr].(*screens.StartScreen); ok {
		start.CancelUpdateDownload()
	}
	return ebiten.Termination
}

func (g *Game) Update() error {
	defer func() {
		if r := recover(); r != nil {
			var lvl *world.Level
			if g.screenMap != nil && g.screenMap[screenui.WorldScr] != nil {
				lvl = g.Level()
			}
			bugreport.HandleCrash(lvl, screenui.ScreenNameToString(g.currentScreen), g.CurrentScreen(), r, debug.Stack())
			panic(r)
		}
	}()

	domain.UpdateCardImages()
	if ebiten.IsWindowBeingClosed() {
		if g.player != nil {
			if err := g.SaveGame(); err != nil {
				fmt.Printf("Error auto-saving: %v\n", err)
			}
		}
		return g.terminate()
	}

	ui.SetPointerBounds(image.Rect(0, 0, g.ScreenW, g.ScreenH))
	ui.UpdatePointer()

	if g.menuVisible() {
		menuOpenBefore := g.gameMenu.IsOpen()
		allowEscapeOpen := g.currentScreen == screenui.WorldScr
		menuName, menuScr, menuErr := g.gameMenu.UpdateMenu(g.ScreenW, g.ScreenH, g.camScale, allowEscapeOpen)
		if menuErr != nil {
			if errors.Is(menuErr, ebiten.Termination) {
				return g.terminate()
			}
			return fmt.Errorf("err updating game menu: %w", menuErr)
		}
		if menuName == screenui.QuitScr {
			return g.terminate()
		}
		if menuScr != nil && menuName != screenui.PopScr && menuName != screenui.NoScr {
			g.screenMap[menuName] = menuScr
		}
		if menuName == screenui.LoadGameScr || menuName == screenui.MiniMapScr {
			g.navigate(menuName)
		}
		if menuName == screenui.BugReportScr {
			g.openBugReport()
		}
		if menuOpenBefore || g.gameMenu.IsOpen() {
			return nil
		}
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyF8) {
		if g.currentScreen != screenui.BugReportScr {
			g.openBugReport()
			return nil
		}
	}

	if inpututil.IsKeyJustPressed(ebiten.KeyM) {
		g.audio.ToggleMute()
	}

	if g.player != nil {
		if inpututil.IsKeyJustPressed(ebiten.KeyF5) {
			if err := g.SaveGame(); err != nil {
				fmt.Printf("Error saving game: %v\n", err)
			} else {
				fmt.Println("Game saved!")
			}
		}

		if inpututil.IsKeyJustPressed(ebiten.KeyR) {
			cur := g.Level()
			l, err := world.NewLevel(g.player)
			if err != nil {
				return fmt.Errorf("failed to create new level: %s", err)
			}
			l.SetIdentity(cur.GameID, cur.Difficulty, cur.PlayerColor)
			l.SetViewport(cur.Viewport)
			if err := applyDebugOptions(l, g.options); err != nil {
				return fmt.Errorf("failed to apply debug options: %w", err)
			}
			g.screenMap[screenui.WorldScr] = screens.NewLevelScreen(l)
		}
	}

	prevScreen := g.currentScreen
	name, screen, err := g.CurrentScreen().Update(g.ScreenW, g.ScreenH, g.camScale)
	if err != nil {
		if errors.Is(err, ebiten.Termination) {
			return g.terminate()
		}
		return fmt.Errorf("err updating %s: %s", screenui.ScreenNameToString(prevScreen), err)
	}
	if name == screenui.QuitScr {
		return g.terminate()
	}

	// Entering the world from the start screen builds the world first.
	if prevScreen == screenui.StartScr && name == screenui.WorldScr {
		if transitionErr := g.handleStartTransition(); transitionErr != nil {
			if startScr, ok := g.screenMap[screenui.StartScr].(*screens.StartScreen); ok {
				startScr.SetLoadError(transitionErr.Error())
				return nil
			}
			return transitionErr
		}
	}

	// Entering the world from the in-game load screen loads the selected save.
	if prevScreen == screenui.LoadGameScr && name == screenui.WorldScr {
		if loadScr, ok := g.screenMap[screenui.LoadGameScr].(*screens.LoadGameScreen); ok && loadScr.SelectedSave != "" {
			savePath := loadScr.SelectedSave
			loadScr.SelectedSave = ""
			if err := g.loadSave(savePath); err != nil {
				loadScr.SetLoadError(err.Error())
				return nil
			}
		}
	}

	// If the screen returned a new instance, register it.
	if screen != nil && name != screenui.PopScr && name != screenui.NoScr {
		if name == g.currentScreen {
			closeLifecycleScreen(g.screenMap[name])
		}
		g.screenMap[name] = screen
	}

	// If the world level signaled a duel ante, construct the duel screen with the encountered enemy.
	if name == screenui.DuelAnteScr && prevScreen != screenui.DuelAnteScr && screen == nil {
		lvl := g.Level()
		if lvl.EncounterPending() {
			if e, idx, ok := lvl.TakeEncounter(); ok {
				g.screenMap[screenui.DuelAnteScr] = screens.NewDuelAnteScreenWithEnemy(lvl, idx)
				e.SetEngaged(true)
			}
		}
	}

	// Check for a random encounter while remaining on the world screen.
	if name == screenui.WorldScr {
		lvl := g.Level()
		if lvl.RandomEncounterPending() {
			if encounter, ok := lvl.TakeRandomEncounterDetails(); ok {
				if encounter.Type == world.EncounterArena {
					g.screenMap[screenui.RandomEncounterScr] = screens.NewArenaEntryScreen(lvl, encounter)
				} else {
					landName := world.TerrainToLandName(encounter.TerrainType)
					g.screenMap[screenui.RandomEncounterScr] = screens.NewRandomEncounterScreen(g.player, landName, encounter.TerrainType)
				}
				name = screenui.RandomEncounterScr
			}
		}
	}

	g.navigate(name)
	screenChanged := g.currentScreen != prevScreen
	if screenChanged {
		g.updateBGM(g.currentScreen)
	}

	// Skip the world frame on the tick the active screen changed so a click that
	// dismissed an overlay (e.g. the quest scroll popping back to the world) is
	// not re-processed by the frame and used to reopen it.
	if !screenChanged && g.CurrentScreen().IsFramed() {
		wfName, wfScreen, wfErr := g.worldFrame.Update(g.ScreenW, g.ScreenH, g.camScale)
		if wfErr != nil {
			if errors.Is(wfErr, ebiten.Termination) {
				return g.terminate()
			}
			return fmt.Errorf("err updating world frame: %s", wfErr)
		}
		if wfName == screenui.QuitScr {
			return g.terminate()
		}
		if wfScreen != nil && wfName != screenui.PopScr && wfName != screenui.NoScr {
			g.screenMap[wfName] = wfScreen
		}
		g.navigate(wfName)
	}

	return nil
}

func (g *Game) Draw(screen *ebiten.Image) {
	defer func() {
		if r := recover(); r != nil {
			var lvl *world.Level
			if g.screenMap != nil && g.screenMap[screenui.WorldScr] != nil {
				lvl = g.Level()
			}
			bugreport.HandleCrash(lvl, screenui.ScreenNameToString(g.currentScreen), g.CurrentScreen(), r, debug.Stack())
			panic(r)
		}
	}()

	cur := g.CurrentScreen()
	if cur.IsOverlay() {
		below := g.screenMap[g.prevScreen]
		// An overlay opened from another overlay - the game menu opening the map
		// - would otherwise be drawn on a menu panel with no world behind it.
		if below != nil && below.IsOverlay() {
			below = g.screenMap[screenui.WorldScr]
		}
		if below != nil {
			below.Draw(screen, g.ScreenW, g.ScreenH, g.camScale)
		}
	}
	cur.Draw(screen, g.ScreenW, g.ScreenH, g.camScale)
	if cur.IsFramed() {
		g.worldFrame.Draw(screen, g.camScale)
	}
	if g.menuVisible() {
		g.gameMenu.Draw(screen, g.ScreenW, g.ScreenH, g.camScale)
	}
	ui.DrawCursor(screen)

	if logging.Enabled(logging.World) && g.screenMap[screenui.WorldScr] != nil {
		charT := g.Level().CharacterTile()
		charP := g.Level().Player.Loc()
		closestCityTile, closestCityDistance := g.Level().FindClosestCity()

		mousePos := ui.Position()
		mouseX, mouseY := mousePos.X, mousePos.Y

		debugText := fmt.Sprintf(
			"Screen: %s\nKEYS WASD N R\nFPS  %0.0f\nTPS  %0.0f\nPOS  %d,%d\nTILE  %d,%d\nMOUSE %d,%d",
			screenui.ScreenNameToString(g.currentScreen), ebiten.ActualFPS(), ebiten.ActualTPS(), charP.X, charP.Y, charT.X, charT.Y, mouseX, mouseY,
		)

		if closestCityTile.X != -1 && closestCityTile.Y != -1 {
			cityTile := g.Level().Tile(closestCityTile)
			debugText += fmt.Sprintf("\nCLOSEST CITY: %s at (%d,%d) dist: %.0f",
				cityTile.City.Name, closestCityTile.X, closestCityTile.Y, closestCityDistance)
		}

		ebitenutil.DebugPrint(screen, debugText)
	}
}

// Layout returns the virtual screen resolution. Widescreen screens expand the
// virtual width to match the window ratio, while legacy screens stay at 4:3.
func (g *Game) Layout(outsideWidth, outsideHeight int) (int, int) {
	w, h := screenui.BaseScreenW, screenui.BaseScreenH
	if cur := g.CurrentScreen(); cur != nil {
		if ws, ok := cur.(screenui.WidescreenScreen); ok && ws.SupportsWidescreen() {
			w = screenui.LayoutWidth(outsideWidth, outsideHeight)
		}
	}
	g.ScreenW = w
	g.ScreenH = h
	return w, h
}

// Audio returns the game's AudioManager for use by screens.
func (g *Game) Audio() *gameaudio.AudioManager {
	return g.audio
}

func (g *Game) updateBGM(screen screenui.ScreenName) {
	if (screen == screenui.CityScr || screen == screenui.DungeonEntryScr) &&
		gameaudio.IsCastleBGM(g.audio.CurrentBGM()) {
		return
	}

	if bgm, ok := fixedScreenBGM(screen); ok {
		g.audio.PlayBGM(bgm)
		return
	}

	switch screen {
	case screenui.CityScr, screenui.BuyCardsScr, screenui.EditDeckScr, screenui.WisemanScr:
		if !gameaudio.IsWorldBGM(g.audio.CurrentBGM()) {
			g.audio.PlayBGM(g.randomCityBGM())
		}
	case screenui.DuelScr:
		g.audio.StopBGM()
	case screenui.DuelAnteScr:
		g.audio.StopBGM()
	default:
		if bgm, ok := endScreenBGM(screen); ok {
			g.audio.PlayBGM(bgm)
		}
	}
}

func fixedScreenBGM(screen screenui.ScreenName) (gameaudio.BGM, bool) {
	switch screen {
	case screenui.StartScr:
		return gameaudio.BGMTitle, true
	case screenui.WorldScr, screenui.MiniMapScr, screenui.DungeonCluesScr, screenui.DungeonClueScr:
		return gameaudio.BGMCity, true
	case screenui.DungeonEntryScr, screenui.DungeonScr:
		return gameaudio.BGMDungeon, true
	default:
		return gameaudio.BGMNone, false
	}
}

func (g *Game) randomCityBGM() gameaudio.BGM {
	cityScreen, ok := g.screenMap[screenui.CityScr].(*screens.CityScreen)
	if !ok || cityScreen.City == nil {
		return gameaudio.RandomCityBGM(int(domain.TierTown))
	}
	return gameaudio.RandomCityBGM(int(cityScreen.City.Tier))
}

func endScreenBGM(screen screenui.ScreenName) (gameaudio.BGM, bool) {
	switch screen {
	case screenui.DuelWinScr:
		return gameaudio.BGMVictory, true
	case screenui.DuelLoseScr:
		return gameaudio.BGMDefeat, true
	case screenui.GameWinScr:
		return gameaudio.BGMWinGame, true
	case screenui.GameLoseScr:
		return gameaudio.BGMDeath, true
	default:
		return gameaudio.BGMNone, false
	}
}

func (g *Game) SaveGame() error {
	if g.player == nil {
		return nil
	}
	level := g.Level()
	savePath, err := save.SaveGame(level)
	if err != nil {
		return fmt.Errorf("failed to save game: %w", err)
	}
	fmt.Printf("Game saved to: %s\n", savePath)
	return nil
}

func LoadSavedGame(savePath string) (*Game, error) {
	am := gameaudio.NewAudioManager()

	scale := 1.0
	screenW := int(1024 * scale)
	screenH := int(768 * scale)

	g := &Game{
		ScreenW:    screenW,
		ScreenH:    screenH,
		camScale:   scale,
		camScaleTo: 1,
		mousePanX:  math.MinInt32,
		mousePanY:  math.MinInt32,
		screenMap:  make(map[screenui.ScreenName]screenui.Screen),
		audio:      am,
	}

	if err := g.loadSave(savePath); err != nil {
		return nil, err
	}

	g.currentScreen = screenui.WorldScr
	g.prevScreen = screenui.WorldScr
	ebiten.SetWindowSize(g.ScreenW, g.ScreenH)

	return g, nil
}

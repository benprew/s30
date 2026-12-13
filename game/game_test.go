package game

import (
	"net/http"
	"net/http/httptest"
	"testing"

	gameaudio "github.com/benprew/s30/game/audio"
	"github.com/benprew/s30/game/bugreport"
	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/screens"
	"github.com/benprew/s30/game/ui/screenui"
	"github.com/hajimehoshi/ebiten/v2"
)

type stubScreen struct {
	overlay  bool
	next     screenui.ScreenName
	err      error
	onUpdate func()
}

func TestOpenBugReportPreservesActiveScreen(t *testing.T) {
	previous := &stubScreen{}
	g := &Game{
		currentScreen: screenui.CityScr,
		screenMap: map[screenui.ScreenName]screenui.Screen{
			screenui.CityScr: previous,
		},
		gameMenu: screens.NewGameMenuScreen(),
	}
	g.gameMenu.Open()
	g.openBugReport()
	if g.gameMenu.IsOpen() {
		t.Error("menu is still open")
	}
	if g.currentScreen != screenui.BugReportScr {
		t.Fatalf("current screen = %v, want BugReportScr", g.currentScreen)
	}
	if _, ok := g.CurrentScreen().(*screens.BugReportScreen); !ok {
		t.Fatalf("current screen type = %T, want BugReportScreen", g.CurrentScreen())
	}
	g.navigate(screenui.PopScr)
	if g.currentScreen != screenui.CityScr || g.CurrentScreen() != previous {
		t.Error("Cancel did not return to the active screen")
	}
}

type closableStubScreen struct {
	stubScreen
	closed bool
}

func (s *closableStubScreen) Close() {
	s.closed = true
}

func TestEndScreenBGM(t *testing.T) {
	tests := []struct {
		screen screenui.ScreenName
		want   gameaudio.BGM
	}{
		{screenui.DuelWinScr, gameaudio.BGMVictory},
		{screenui.DuelLoseScr, gameaudio.BGMDefeat},
		{screenui.GameWinScr, gameaudio.BGMWinGame},
		{screenui.GameLoseScr, gameaudio.BGMDeath},
	}
	for _, test := range tests {
		got, ok := endScreenBGM(test.screen)
		if !ok || got != test.want {
			t.Errorf("endScreenBGM(%v) = %v, %t; want %v, true", test.screen, got, ok, test.want)
		}
	}
}

func TestDuelScreenStopsBGM(t *testing.T) {
	am := gameaudio.NewAudioManager()
	am.Mute()
	am.PlayBGM(gameaudio.BGMBattle)
	g := &Game{audio: am}

	g.updateBGM(screenui.DuelScr)

	if got := am.CurrentBGM(); got != gameaudio.BGMNone {
		t.Fatalf("duel BGM = %v, want BGMNone", got)
	}
}

func TestCityTransitionKeepsCastleBGM(t *testing.T) {
	am := gameaudio.NewAudioManager()
	am.Mute()
	am.PlayBGM(gameaudio.BGMCastleRed)
	g := &Game{audio: am}

	g.updateBGM(screenui.CityScr)

	if got := am.CurrentBGM(); got != gameaudio.BGMCastleRed {
		t.Fatalf("city BGM = %v, want castle entry theme", got)
	}
}

func TestFixedScreenBGM(t *testing.T) {
	tests := []struct {
		screen screenui.ScreenName
		want   gameaudio.BGM
	}{
		{screenui.StartScr, gameaudio.BGMTitle},
		{screenui.WorldScr, gameaudio.BGMCity},
		{screenui.MiniMapScr, gameaudio.BGMCity},
		{screenui.DungeonCluesScr, gameaudio.BGMCity},
		{screenui.DungeonClueScr, gameaudio.BGMCity},
		{screenui.DungeonEntryScr, gameaudio.BGMDungeon},
		{screenui.DungeonScr, gameaudio.BGMDungeon},
	}
	for _, test := range tests {
		got, ok := fixedScreenBGM(test.screen)
		if !ok || got != test.want {
			t.Errorf("fixedScreenBGM(%v) = %v, %t; want %v, true", test.screen, got, ok, test.want)
		}
	}
}

func (s *stubScreen) Update(W, H int, scale float64) (screenui.ScreenName, screenui.Screen, error) {
	if s.onUpdate != nil {
		s.onUpdate()
	}
	if s.next != 0 || s.err != nil {
		return s.next, nil, s.err
	}
	return screenui.NoScr, nil, nil
}
func (s *stubScreen) Draw(screen *ebiten.Image, W, H int, scale float64) {}
func (s *stubScreen) IsFramed() bool                                     { return false }
func (s *stubScreen) IsOverlay() bool                                    { return s.overlay }

// The menu opening the map chains two overlays. Popping back onto the menu would
// leave nothing drawing the world behind it, which is what showed as a black
// screen; the pop lands on the world instead.
func TestNavigatePopSkipsOverlays(t *testing.T) {
	g := newTestGame()
	g.screenMap[screenui.GameMenuScr] = &stubScreen{overlay: true}

	g.navigate(screenui.GameMenuScr)
	g.navigate(screenui.MiniMapScr)
	g.navigate(screenui.PopScr)

	if g.currentScreen != screenui.WorldScr {
		t.Errorf("currentScreen = %v, want WorldScr", g.currentScreen)
	}
}

func TestNavigatePopFromDungeonCluesAfterDetailLandsOnWorld(t *testing.T) {
	g := newTestGame()
	g.screenMap[screenui.DungeonCluesScr] = &stubScreen{overlay: true}
	g.screenMap[screenui.DungeonClueScr] = &stubScreen{overlay: true}

	g.navigate(screenui.DungeonCluesScr)
	g.navigate(screenui.DungeonClueScr)
	g.navigate(screenui.DungeonCluesScr)
	g.navigate(screenui.PopScr)

	if g.currentScreen != screenui.WorldScr {
		t.Errorf("currentScreen = %v, want WorldScr", g.currentScreen)
	}
}

func TestNavigatePopFromLoadGameScrLandsOnWorld(t *testing.T) {
	g := newTestGame()
	g.screenMap[screenui.GameMenuScr] = &stubScreen{overlay: true}
	g.screenMap[screenui.LoadGameScr] = &stubScreen{overlay: true}

	g.navigate(screenui.GameMenuScr)
	g.navigate(screenui.LoadGameScr)
	g.navigate(screenui.PopScr)

	if g.currentScreen != screenui.WorldScr {
		t.Errorf("currentScreen = %v, want WorldScr", g.currentScreen)
	}
}

// A screen nobody registered would hand the draw a nil. The player stays where
// they are instead of the game falling over.
func TestNavigateToUnregisteredScreenStaysPut(t *testing.T) {
	g := newTestGame()
	g.screenMap[screenui.GameMenuScr] = &stubScreen{overlay: true}
	g.navigate(screenui.GameMenuScr)

	g.navigate(screenui.EditDeckScr)

	if g.currentScreen != screenui.GameMenuScr {
		t.Errorf("currentScreen = %v, want to stay on GameMenuScr", g.currentScreen)
	}
	if g.prevScreen != screenui.WorldScr {
		t.Errorf("prevScreen = %v, want WorldScr", g.prevScreen)
	}
}

func newTestGame() *Game {
	return &Game{
		currentScreen: screenui.WorldScr,
		prevScreen:    screenui.WorldScr,
		screenMap: map[screenui.ScreenName]screenui.Screen{
			screenui.WorldScr:   &stubScreen{},
			screenui.MiniMapScr: &stubScreen{overlay: true},
		},
	}
}

func TestNavigateToNewScreen(t *testing.T) {
	g := newTestGame()
	g.navigate(screenui.MiniMapScr)
	if g.currentScreen != screenui.MiniMapScr {
		t.Errorf("currentScreen = %v, want MiniMapScr", g.currentScreen)
	}
	if g.prevScreen != screenui.WorldScr {
		t.Errorf("prevScreen = %v, want WorldScr", g.prevScreen)
	}
}

func TestNavigateClosesPreviousLifecycleScreen(t *testing.T) {
	previous := &closableStubScreen{}
	g := newTestGame()
	g.screenMap[screenui.WorldScr] = previous
	g.screenMap[screenui.CityScr] = &stubScreen{}

	g.navigate(screenui.CityScr)

	if !previous.closed {
		t.Fatal("navigate did not close the previous lifecycle screen")
	}
}

func TestNavigateToOverlayDoesNotCloseUnderlyingLifecycleScreen(t *testing.T) {
	duel := &closableStubScreen{}
	g := newTestGame()
	g.screenMap[screenui.DuelScr] = duel
	g.currentScreen = screenui.DuelScr

	g.navigate(screenui.MiniMapScr)
	if duel.closed {
		t.Fatal("opening an overlay must not close the underlying duel screen")
	}

	g.navigate(screenui.PopScr)
	if duel.closed {
		t.Fatal("popping an overlay must not close the underlying duel screen")
	}
	if g.currentScreen != screenui.DuelScr {
		t.Fatalf("currentScreen = %v, want DuelScr", g.currentScreen)
	}
}

func TestNavigateChainedOverlaysReturnToDuelWithoutClosing(t *testing.T) {
	duel := &closableStubScreen{}
	g := newTestGame()
	g.screenMap[screenui.DuelScr] = duel
	g.screenMap[screenui.DungeonCluesScr] = &stubScreen{overlay: true}
	g.screenMap[screenui.DungeonClueScr] = &stubScreen{overlay: true}
	g.currentScreen = screenui.DuelScr

	g.navigate(screenui.MiniMapScr)
	g.navigate(screenui.DungeonClueScr)
	g.navigate(screenui.DungeonCluesScr)
	g.navigate(screenui.PopScr)

	if duel.closed {
		t.Fatal("chaining overlays must not close the underlying duel screen")
	}
	if g.currentScreen != screenui.DuelScr {
		t.Fatalf("currentScreen = %v, want DuelScr", g.currentScreen)
	}
}

func TestNavigateFromOverlayToNewBaseScreenClosesSuspendedLifecycleScreen(t *testing.T) {
	duel := &closableStubScreen{}
	g := newTestGame()
	g.screenMap[screenui.DuelScr] = duel
	g.screenMap[screenui.LoadGameScr] = &stubScreen{overlay: true}
	g.currentScreen = screenui.DuelScr

	g.navigate(screenui.LoadGameScr)
	if duel.closed {
		t.Fatal("opening LoadGameScr must not close the underlying duel screen")
	}

	g.navigate(screenui.WorldScr)
	if !duel.closed {
		t.Fatal("replacing the suspended duel screen with WorldScr must close the duel screen")
	}
	if g.currentScreen != screenui.WorldScr {
		t.Fatalf("currentScreen = %v, want WorldScr", g.currentScreen)
	}
}

func TestOpenBugReportDuringDuelPreservesDuelLifecycle(t *testing.T) {
	duel := &closableStubScreen{}
	g := &Game{
		currentScreen: screenui.DuelScr,
		screenMap: map[screenui.ScreenName]screenui.Screen{
			screenui.DuelScr: duel,
		},
		gameMenu: screens.NewGameMenuScreen(),
	}
	g.gameMenu.Open()
	g.openBugReport()
	if duel.closed {
		t.Fatal("opening bug report overlay must not close the duel screen")
	}
	g.navigate(screenui.PopScr)
	if duel.closed || g.currentScreen != screenui.DuelScr {
		t.Fatalf("after pop: closed=%v currentScreen=%v, want false and DuelScr", duel.closed, g.currentScreen)
	}
}

func TestNavigatePopReturnsToPrevious(t *testing.T) {
	g := newTestGame()
	g.navigate(screenui.MiniMapScr)
	g.navigate(screenui.PopScr)
	if g.currentScreen != screenui.WorldScr {
		t.Errorf("after Pop currentScreen = %v, want WorldScr", g.currentScreen)
	}
}

func TestNavigateNoScrIsNoOp(t *testing.T) {
	g := newTestGame()
	g.navigate(screenui.NoScr)
	if g.currentScreen != screenui.WorldScr || g.prevScreen != screenui.WorldScr {
		t.Errorf("NoScr changed screens: cur=%v prev=%v", g.currentScreen, g.prevScreen)
	}
}

func TestNavigateSameScreenDoesNotClobberPrev(t *testing.T) {
	g := newTestGame()
	g.navigate(screenui.CityScr)
	g.navigate(screenui.CityScr) // staying put must not lose the back target
	if g.prevScreen != screenui.WorldScr {
		t.Errorf("prevScreen = %v, want WorldScr (unchanged when staying)", g.prevScreen)
	}
}

type panickingScreen struct {
	stubScreen
}

func (s *panickingScreen) Update(W, H int, scale float64) (screenui.ScreenName, screenui.Screen, error) {
	panic("test screen update panic")
}

func TestGameUpdateRecoversAndReportsPanic(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"issue_url":"https://github.test/issues/42"}`))
	}))
	defer server.Close()
	t.Setenv(bugreport.EnvWorkerURL, server.URL+"/api/bug-reports")
	g := newTestGame()
	g.screenMap[screenui.WorldScr] = &panickingScreen{}

	defer func() {
		r := recover()
		if r == nil {
			t.Fatal("Expected panic to be re-thrown after crash handling")
		}
		if r != "test screen update panic" {
			t.Errorf("Recovered %v, want test screen update panic", r)
		}
	}()

	_ = g.Update()
}

func TestGameUpdateTerminatesOnQuitScr(t *testing.T) {
	g := newTestGame()
	g.screenMap[screenui.WorldScr] = &stubScreen{next: screenui.QuitScr}

	err := g.Update()
	if err != ebiten.Termination {
		t.Fatalf("Update() error = %v, want ebiten.Termination", err)
	}
}

func TestGameUpdateTerminatesOnTerminationError(t *testing.T) {
	g := newTestGame()
	g.screenMap[screenui.WorldScr] = &stubScreen{err: ebiten.Termination}

	err := g.Update()
	if err != ebiten.Termination {
		t.Fatalf("Update() error = %v, want ebiten.Termination", err)
	}
}

func TestGameMenuVisible(t *testing.T) {
	g := newTestGame()
	g.gameMenu = screens.NewGameMenuScreen()

	if g.menuVisible() {
		t.Error("menuVisible should be false when player is nil")
	}

	p, err := domain.NewPlayer("Hero", nil, false, domain.DifficultyEasy, domain.ColorRed)
	if err != nil {
		t.Fatalf("failed to create player: %v", err)
	}
	g.player = p

	g.currentScreen = screenui.WorldScr
	if !g.menuVisible() {
		t.Error("menuVisible should be true on WorldScr")
	}

	g.currentScreen = screenui.StartScr
	if g.menuVisible() {
		t.Error("menuVisible should be false on StartScr")
	}

	g.currentScreen = screenui.BugReportScr
	if g.menuVisible() {
		t.Error("menuVisible should be false on BugReportScr")
	}

	g.currentScreen = screenui.LoadGameScr
	if g.menuVisible() {
		t.Error("menuVisible should be false on LoadGameScr")
	}

	g.currentScreen = screenui.CityScr
	if !g.menuVisible() {
		t.Error("menuVisible should be true on CityScr")
	}

	g.currentScreen = screenui.DuelScr
	if !g.menuVisible() {
		t.Error("menuVisible should be true on DuelScr")
	}
}

func TestGameMenuUpdateProcessedFirstWhenOpen(t *testing.T) {
	g := newTestGame()
	p, err := domain.NewPlayer("Hero", nil, false, domain.DifficultyEasy, domain.ColorRed)
	if err != nil {
		t.Fatalf("failed to create player: %v", err)
	}
	g.player = p

	screenUpdated := false
	screen := &stubScreen{
		onUpdate: func() {
			screenUpdated = true
		},
	}
	g.screenMap[screenui.WorldScr] = screen
	g.currentScreen = screenui.WorldScr

	g.gameMenu = screens.NewGameMenuScreen()
	g.gameMenu.Open()

	err = g.Update()
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}

	if screenUpdated {
		t.Error("CurrentScreen().Update() should NOT be called when gameMenu is open")
	}
}

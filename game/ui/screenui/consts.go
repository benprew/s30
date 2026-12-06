package screenui

import "github.com/hajimehoshi/ebiten/v2"

type ScreenName int

const (
	QuitScr             = -3 // exits the game
	NoScr               = -2 // means "No naviagation"
	PopScr              = -1 // used by transparent overlays
	StartScr ScreenName = iota
	WorldScr
	MiniMapScr
	CityScr
	BuyCardsScr
	EditDeckScr
	DuelAnteScr
	DuelScr
	DuelWinScr
	DuelLoseScr
	WisemanScr
	RandomEncounterScr
	DungeonEntryScr
	DungeonScr
	QuestRewardScr
	QuestScrollScr
	GameWinScr
	GameLoseScr
	BugReportScr
	// Appended rather than slotted in beside QuestScrollScr: these values are
	// iota-derived, so inserting one in the middle renumbers every screen after
	// it.
	GameMenuScr
	LoadGameScr
	DungeonCluesScr
	DungeonClueScr
)

type Screen interface {
	Update(W, H int, scale float64) (ScreenName, Screen, error)
	Draw(screen *ebiten.Image, W, H int, scale float64)
	IsFramed() bool  // True if we should draw the world frame
	IsOverlay() bool // True if transparent: the previous screen is drawn underneath
}

// screenNameToString converts a ScreenName to its string representation for debugging.
func ScreenNameToString(sn ScreenName) string {
	switch sn {
	case StartScr:
		return "Start"
	case WorldScr:
		return "World"
	case MiniMapScr:
		return "MiniMap"
	case CityScr:
		return "City"
	case BuyCardsScr:
		return "BuyCards"
	case EditDeckScr:
		return "EditDeck"
	case DuelAnteScr:
		return "DuelAnte"
	case DuelScr:
		return "Duel"
	case DuelWinScr:
		return "DuelWin"
	case DuelLoseScr:
		return "DuelLose"
	case WisemanScr:
		return "Wiseman"
	case RandomEncounterScr:
		return "RandomEncounter"
	case DungeonEntryScr:
		return "DungeonEntry"
	case DungeonScr:
		return "Dungeon"
	case QuestRewardScr:
		return "QuestReward"
	case QuestScrollScr:
		return "QuestScroll"
	case GameWinScr:
		return "GameWin"
	case GameLoseScr:
		return "GameLose"
	case BugReportScr:
		return "BugReport"
	case GameMenuScr:
		return "GameMenu"
	case LoadGameScr:
		return "LoadGame"
	case DungeonCluesScr:
		return "DungeonClues"
	case DungeonClueScr:
		return "DungeonClue"
	case QuitScr:
		return "Quit"
	default:
		return "Unknown"
	}
}

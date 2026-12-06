package minimap

import (
	"image"
	"testing"

	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui/elements"
	"github.com/benprew/s30/game/ui/screenui"
	"github.com/benprew/s30/game/world"
)

func TestMiniMapButtonsArePreScaled(t *testing.T) {
	miniMap := NewMiniMap(nil)

	for _, button := range miniMap.buttons {
		if got, want := button.Bounds.Dx(), 148; got != want {
			t.Fatalf("button width = %d; want %d", got, want)
		}
		if got, want := button.Bounds.Dy(), 43; got != want {
			t.Fatalf("button height = %d; want %d", got, want)
		}
	}
}

func TestMiniMapArtworkIsPreScaled(t *testing.T) {
	miniMap := NewMiniMap(nil)

	if got, want := miniMap.frame.Bounds().Size(), image.Pt(1024, 768); got != want {
		t.Fatalf("frame size = %v; want %v", got, want)
	}
	if got, want := miniMap.terrainSprite[0][0].Bounds().Size(), image.Pt(20, 20); got != want {
		t.Fatalf("terrain sprite size = %v; want %v", got, want)
	}
}

func TestMiniMapTextIsPreScaledAndCentered(t *testing.T) {
	miniMap := NewMiniMap(nil)

	if got, want := miniMap.fontFace.Size, 14*SCALE; got != want {
		t.Fatalf("font size = %v; want %v", got, want)
	}
	for _, button := range miniMap.buttons {
		if got, want := button.ButtonText.VAlign, elements.AlignMiddle; got != want {
			t.Fatalf("button vertical alignment = %v; want %v", got, want)
		}
	}
}

func TestMiniMapHasDungeonsButtonAndSwitchesModes(t *testing.T) {
	d1 := &domain.Dungeon{Name: "Whispering Crypt", Color: domain.ColorBlack, Difficulty: domain.DungeonDifficultyMedium, MapTile: image.Pt(4, 5)}
	d2 := &domain.Dungeon{Name: "Sunken Vault", Color: domain.ColorBlue, Difficulty: domain.DungeonDifficultyEasy, MapTile: image.Pt(9, 8)}
	domain.PopulateDungeonClues(d1, "Azar Haven", "North")
	domain.PopulateDungeonClues(d2, "Talrand Mere", "East")
	d1.RevealClue(domain.CluePopulation)

	lvl := &world.Level{Dungeons: []*domain.Dungeon{d1, d2}}
	m := NewMiniMap(lvl)

	foundDungeonsBtn := false
	for _, b := range m.buttons {
		if b.ID == dungeonsButtonID {
			foundDungeonsBtn = true
			break
		}
	}
	if !foundDungeonsBtn {
		t.Fatal("expected Dungeons button in minimap top bar")
	}

	m.OpenDungeonClues()
	if m.mode != miniMapModeDungeonList {
		t.Fatalf("mode = %v, want miniMapModeDungeonList", m.mode)
	}
	if m.dungeonBoardBg == nil {
		t.Fatal("expected original Dung_Bd background to be pre-loaded")
	}
	if got, want := m.dungeonBoardBg.Bounds().Size(), image.Pt(1024, 768); got != want {
		t.Fatalf("dungeonBoardBg size = %v; want %v", got, want)
	}

	discovered := m.discoveredDungeons()
	if len(discovered) != 1 || discovered[0] != d1 {
		t.Fatalf("discoveredDungeons = %v, want [%s]", discovered, d1.Name)
	}

	nextName, nextScr := m.openDungeonClueScreen(d1)
	if nextName != screenui.DungeonClueScr {
		t.Fatalf("nextName = %v, want DungeonClueScr", nextName)
	}
	clueScr, ok := nextScr.(*DungeonClueScreen)
	if !ok || clueScr.dungeon != d1 || clueScr.returnScr != screenui.DungeonCluesScr {
		t.Fatalf("unexpected clue screen: %+v", nextScr)
	}
}

func TestMiniMapOnlyDrawsDungeonsWithLocationClue(t *testing.T) {
	hidden := &domain.Dungeon{Name: "Hidden", MapTile: image.Pt(2, 2)}
	popOnly := &domain.Dungeon{Name: "PopOnly", MapTile: image.Pt(3, 3)}
	located := &domain.Dungeon{Name: "Located", MapTile: image.Pt(4, 4)}
	domain.PopulateDungeonClues(hidden, "Town", "North")
	domain.PopulateDungeonClues(popOnly, "Town", "East")
	domain.PopulateDungeonClues(located, "Town", "South")
	popOnly.RevealClue(domain.CluePopulation)
	located.RevealClue(domain.ClueLocation)

	if hidden.IsVisibleOnMiniMap() {
		t.Error("hidden dungeon must not appear on minimap")
	}
	if popOnly.IsVisibleOnMiniMap() {
		t.Error("dungeon without location clue must not appear on minimap")
	}
	if !located.IsVisibleOnMiniMap() {
		t.Error("dungeon with location clue must appear on minimap")
	}
}


package minimap

import (
	"image"
	"testing"

	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui/screenui"
	"github.com/benprew/s30/game/world"
)

func TestNewDungeonClueScreenUsesOriginalArtAndOnlyDoneButton(t *testing.T) {
	d := &domain.Dungeon{Name: "Whispering Crypt", Difficulty: domain.DungeonDifficultyEasy, Color: domain.ColorWhite, MapTile: image.Pt(5, 6)}
	domain.PopulateDungeonClues(d, "Azar Haven", "West")
	d.RevealClue(domain.ClueLocation)

	highlight := domain.ClueLocation
	s := NewDungeonClueScreen(d, &world.Level{}, screenui.DungeonCluesScr, nil, &highlight)

	if s.bg == nil || s.bg.Bounds().Size() != image.Pt(1024, 768) {
		t.Fatalf("clue background size = %v, want 1024x768", s.bg.Bounds().Size())
	}
	if s.doneBtn == nil || s.doneBtn.ButtonText.Text != "Done" {
		t.Fatalf("expected Done button from Cluebutn.pic, got %+v", s.doneBtn)
	}
	if !s.IsOverlay() || s.IsFramed() {
		t.Errorf("overlay=%v framed=%v, want true, false", s.IsOverlay(), s.IsFramed())
	}
	if s.returnScr != screenui.DungeonCluesScr {
		t.Errorf("returnScr = %v, want DungeonCluesScr", s.returnScr)
	}
	if s.highlight == nil || *s.highlight != domain.ClueLocation {
		t.Errorf("highlight = %v, want ClueLocation", s.highlight)
	}
}

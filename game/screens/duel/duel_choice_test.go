package duel

import (
	"image"
	"strconv"
	"testing"

	"github.com/benprew/mage-go/pkg/mage"
	"github.com/benprew/mage-go/pkg/mage/interactive"
	"github.com/benprew/s30/game/domain"
	"github.com/hajimehoshi/ebiten/v2"
)

func TestLargeChoiceStartsOnScreenInMultipleColumns(t *testing.T) {
	const width, height = 1024, 768
	s := &DuelScreen{choiceRequest: &interactive.ChoiceRequest{Type: interactive.ChoiceNumber}}
	for i := range 75 {
		s.choiceRequest.Options = append(s.choiceRequest.Options, interactive.ChoiceOption{Label: strconv.Itoa(i)})
	}

	s.updateChoiceUI(width, height, selectorInput{})

	first, second := s.choice.buttons[0].Bounds, s.choice.buttons[1].Bounds
	if !first.In(image.Rect(0, 0, width, height)) {
		t.Errorf("first choice bounds %v extend beyond the screen", first)
	}
	if first.Min.Y != second.Min.Y || first.Max.X > second.Min.X {
		t.Errorf("first two options should be side by side, got %v and %v", first, second)
	}
	if layout := s.textChoiceLayout(width, height); layout.end >= 75 || layout.maxScroll == 0 {
		t.Fatalf("options should extend beyond the first view, got %+v", layout)
	}

	s.choice.sourceImage = ebiten.NewImage(245, 342)
	s.choice.selector.scrollRow = 75
	s.updateChoiceUI(width, height, selectorInput{})
	layout := s.textChoiceLayout(width, height)
	last := s.choice.buttons[74].Bounds
	previous, _ := duelPageButtonBounds(width/2, height)
	if layout.titleY < 0 || !layout.showSource || layout.end != 75 || !last.In(image.Rect(0, 0, width, previous.Min.Y)) {
		t.Errorf("scrolled choice layout with preview is out of bounds: %+v, last button %v", layout, last)
	}
}

func TestLibraryChoiceShowsEachCardNameWithCopyCount(t *testing.T) {
	responses := make(chan interactive.ChoiceResponse, 2)
	human := interactive.NewHumanPlayerWithChannels("You", nil, nil, nil, responses)
	forest, otherForest, island := mage.NewLand("Forest"), mage.NewLand("Forest"), mage.NewLand("Island")
	human.SetLibrary([]*mage.Card{forest, otherForest, island})
	req := &interactive.ChoiceRequest{
		Type: interactive.ChoiceCardFromLibrary,
		Options: []interactive.ChoiceOption{
			{ID: forest.ID(), Label: "Forest"},
			{ID: otherForest.ID(), Label: "Forest"},
			{ID: island.ID(), Label: "Island"},
			{Label: "Done"},
		},
	}
	s := &DuelScreen{human: human, choiceRequest: req}

	s.initChoiceUI()

	if got := len(s.choice.cards); got != 2 {
		t.Fatalf("got %d card tiles, want Forest and Island", got)
	}
	if option := s.choice.cards[0]; option.card == nil || option.id != forest.ID() || option.label != "Forest" ||
		option.badgeCount() != 2 || option.copyCount() != 1 || option.optionIndex != 0 || s.choice.buttons != nil {
		t.Fatalf("Forest should show copy count 2 with single-click selection, got %+v", option)
	}
	if option := s.choice.cards[1]; option.id != island.ID() || option.label != "Island" ||
		option.badgeCount() != 1 || option.optionIndex != 2 {
		t.Fatalf("Island should map to option 2, got %+v", option)
	}
	if s.choice.doneLabel != "Done" || s.choice.doneIndex != 3 {
		t.Fatalf("Done should be a footer button for option 3, got %q (%d)", s.choice.doneLabel, s.choice.doneIndex)
	}

	layout := s.choice.selector.layout(1024, 768, len(s.choice.cards))
	s.updateChoiceUI(1024, 768, selectorClick(layout.cardBounds(0)))
	select {
	case response := <-responses:
		if len(response.SelectedIDs) != 1 || response.SelectedIDs[0] != forest.ID() {
			t.Fatalf("got response %+v, want Forest on single click", response)
		}
	default:
		t.Fatal("single mouse click on identical library copies should select immediately")
	}

	s.choiceRequest = req
	s.initChoiceUI()
	s.updateChoiceUI(1024, 768, selectorClick(layout.doneBounds(768)))
	select {
	case response := <-responses:
		if len(response.SelectedIDs) != 1 || response.SelectedIDs[0] != req.Options[3].ID {
			t.Fatalf("got response %+v, want Done option", response)
		}
	default:
		t.Fatal("clicking Done footer button should respond with Done")
	}
}

func TestLibraryChoiceReservesSpaceForCardMagnification(t *testing.T) {
	const width, height = 1024, 768
	human, _ := newTestHuman()
	req := &interactive.ChoiceRequest{Type: interactive.ChoiceCardFromLibrary}
	var library []*mage.Card
	for _, def := range domain.CARDS[:75] {
		card := mage.NewLand(def.Name())
		library = append(library, card)
		req.Options = append(req.Options, interactive.ChoiceOption{ID: card.ID(), Label: card.Name()})
	}
	human.SetLibrary(library)
	s := &DuelScreen{human: human, choiceRequest: req}
	s.initChoiceUI()

	layout := s.choice.selector.layout(width, height, len(s.choice.cards))
	if layout.columns != 6 || layout.end-layout.first != 36 {
		t.Fatalf("layout = %+v, want 36 cards beside the magnifier", layout)
	}
	if size := layout.cardBounds(0).Size(); size != image.Pt(domain.CardArtMiniWidth, domain.CardArtMiniHeight) {
		t.Fatalf("tile size %v should match the artwork", size)
	}
	preview := layout.previewBounds
	if preview.Dx() < domain.CardFullWidth || preview.Dy() < domain.CardFullHeight {
		t.Fatalf("preview %v must fit a full card", preview)
	}
	secondTile := layout.cardBounds(1)
	selector := &s.choice.selector
	if hit := selector.hover(layout, s.choice.cards, secondTile.Min.Add(image.Pt(1, 1))); hit != 1 || selector.previewID != library[1].ID() {
		t.Fatalf("hovered tile %d, magnifying %v, want second card", hit, selector.previewID)
	}
	if hit := selector.hover(layout, s.choice.cards, preview.Min.Add(image.Pt(1, 1))); hit != -1 || selector.previewID != library[1].ID() {
		t.Fatalf("preview pane hit tile %d and magnified %v, want second card to remain magnified", hit, selector.previewID)
	}

	selector.scrollRow = layout.maxScroll
	layout = s.choice.selector.layout(width, height, len(s.choice.cards))
	previous, _ := duelPageButtonBounds(layout.centerX, height)
	lastTile := layout.cardBounds(len(library) - 1)
	if layout.previewBounds != preview || layout.end != len(library) ||
		lastTile.Overlaps(preview) || !lastTile.In(image.Rect(0, 0, width, previous.Min.Y)) {
		t.Fatalf("last tile %v or preview %v out of place after scrolling", lastTile, layout.previewBounds)
	}
}

func TestChoiceKeepsSameNameOptionsOutsideLibrary(t *testing.T) {
	human, _ := newTestHuman()
	forest, otherForest := mage.NewLand("Forest"), mage.NewLand("Forest")
	human.SetHand([]*mage.Card{forest, otherForest})
	s := &DuelScreen{human: human, game: mage.NewGame(human, mage.NewBasePlayer("Opponent")), choiceRequest: &interactive.ChoiceRequest{
		Type: interactive.ChoiceCardFromLibrary,
		Options: []interactive.ChoiceOption{
			{ID: forest.ID(), Label: "Forest"},
			{ID: otherForest.ID(), Label: "Forest"},
		},
	}}

	s.initChoiceUI()

	if got := len(s.choice.cards); got != 2 {
		t.Fatalf("got %d choices, want both Forests", got)
	}
	if s.choice.cards[1].id != otherForest.ID() {
		t.Fatal("second choice should retain the second Forest's image key")
	}
}

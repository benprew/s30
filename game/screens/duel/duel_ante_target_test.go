package duel

import (
	"testing"
	"uuid"

	_ "github.com/benprew/mage-go/cards"
	"github.com/benprew/mage-go/pkg/mage"
	"github.com/benprew/mage-go/pkg/mage/core"
	"github.com/benprew/mage-go/pkg/mage/interactive"
)

func newAnteTargetScreen() (*DuelScreen, interactive.ActionOption, chan interactive.PriorityAction, uuid.UUID, uuid.UUID) {
	human, responses := newTestHuman()
	yourAnteID := uuid.New()
	oppAnteID := uuid.New()
	action := interactive.ActionOption{
		Type:         interactive.ActionCastSpell,
		CardID:       uuid.New(),
		CardName:     "Darkpact",
		NeedsTarget:  true,
		TargetType:   mage.TargetCardInAnte(),
		ValidTargets: []uuid.UUID{yourAnteID, oppAnteID},
	}
	state := &interactive.GameState{
		You: interactive.PlayerState{
			ID:   human.PlayerID(),
			Name: "You",
			Ante: []interactive.CardState{{ID: yourAnteID, Name: "Grizzly Bears"}},
		},
		Opponent: interactive.PlayerState{
			ID:   uuid.New(),
			Name: "Conjurer",
			Ante: []interactive.CardState{{ID: oppAnteID, Name: "Black Lotus"}},
		},
	}
	s := &DuelScreen{
		human:    human,
		self:     &duelPlayer{name: "You"},
		opponent: &duelPlayer{name: "Conjurer"},
		lastMsg:  &interactive.GameMsg{State: state},
	}
	return s, action, responses, yourAnteID, oppAnteID
}

func TestAnteTargetChooserDisplaysAllLegalAnteCardsAndSelects(t *testing.T) {
	s, action, responses, yourAnteID, oppAnteID := newAnteTargetScreen()
	s.enterTargetingMode(action.CardID, action.CardName, []interactive.ActionOption{action})

	if !s.isChoosingAnteTarget() {
		t.Fatal("expected the ante target chooser")
	}
	if !s.canCancel() {
		t.Fatal("expected cancel to be available while choosing an ante target")
	}
	if view := s.anteTargetSelectorView(); view.title != "Choose a target for Darkpact" || !view.selectable || view.closeOutside {
		t.Fatalf("ante selector view = %+v, want selectable Darkpact targeting view", view)
	}

	cards := s.anteTargetCards()
	if len(cards) != 2 {
		t.Fatalf("chooser has %d cards, want 2", len(cards))
	}
	if cards[0].id != oppAnteID || cards[0].detail != "Conjurer's ante" {
		t.Fatalf("first ante card = %+v, want opponent ante card", cards[0])
	}
	if cards[1].id != yourAnteID || cards[1].detail != "Your ante" {
		t.Fatalf("second ante card = %+v, want player ante card", cards[1])
	}

	layout := s.zoneSelector.layout(1024, 768, len(cards))
	click := selectorClick(layout.cardBounds(0))
	s.updateAnteTargetSelector(1024, 768, selectorInput{position: click.position})
	if s.zoneSelector.previewID != oppAnteID || len(responses) != 0 {
		t.Fatal("hover should preview the ante card without submitting it")
	}

	s.updateAnteTargetSelector(1024, 768, click)
	select {
	case got := <-responses:
		if len(got.Targets) != 1 || got.Targets[0] != oppAnteID {
			t.Fatalf("targets = %v, want [%v]", got.Targets, oppAnteID)
		}
	default:
		t.Fatal("expected Darkpact action to be submitted")
	}
	if s.isChoosingAnteTarget() || s.targetingCardID != uuid.Nil() {
		t.Fatal("ante target chooser should close after selection")
	}
}

func TestAnteTargetGroupsDuplicateNamesAcrossPlayers(t *testing.T) {
	s, action, responses, yourAnteID, oppAnteID := newAnteTargetScreen()
	s.lastMsg.State.You.Ante[0].Name = "Swamp"
	s.lastMsg.State.Opponent.Ante[0].Name = "Swamp"
	s.enterTargetingMode(action.CardID, action.CardName, []interactive.ActionOption{action})

	cards := s.anteTargetCards()
	if len(cards) != 1 || cards[0].copyCount() != 2 {
		t.Fatalf("expected one grouped card with 2 copies, got %+v", cards)
	}
	oppCopy, yourCopy := cards[0].copyAt(0), cards[0].copyAt(1)
	if oppCopy.id != oppAnteID || oppCopy.detail != "Conjurer's ante" ||
		yourCopy.id != yourAnteID || yourCopy.detail != "Your ante" {
		t.Fatalf("grouped copies lost ante ownership details: opp=%+v you=%+v", oppCopy, yourCopy)
	}

	layout := s.zoneSelector.layout(1024, 768, len(cards))
	s.updateAnteTargetSelector(1024, 768, selectorClick(layout.cardBounds(0)))
	_, next := layout.copyBounds(true)
	s.updateAnteTargetSelector(1024, 768, selectorClick(next))
	if s.zoneSelector.previewID != yourAnteID || len(responses) != 0 {
		t.Fatal("switching copies should preview your ante card before submitting")
	}
	s.updateAnteTargetSelector(1024, 768, selectorClick(layout.selectBounds()))
	select {
	case got := <-responses:
		if len(got.Targets) != 1 || got.Targets[0] != yourAnteID {
			t.Fatalf("targets = %v, want [%v]", got.Targets, yourAnteID)
		}
	default:
		t.Fatal("Select should submit the previewed ante card")
	}
}

func TestAnteTargetTouchRequiresConfirmation(t *testing.T) {
	s, action, responses, _, oppAnteID := newAnteTargetScreen()
	s.enterTargetingMode(action.CardID, action.CardName, []interactive.ActionOption{action})
	cards := s.anteTargetCards()
	layout := s.zoneSelector.layout(1024, 768, len(cards))

	s.updateAnteTargetSelector(1024, 768, selectorTap(layout.cardBounds(0)))
	if len(responses) != 0 || !s.isChoosingAnteTarget() || s.zoneSelector.previewID != oppAnteID {
		t.Fatal("touch tap should preview the ante card and wait for confirmation")
	}
	s.updateAnteTargetSelector(1024, 768, selectorTap(layout.selectBounds()))
	select {
	case got := <-responses:
		if len(got.Targets) != 1 || got.Targets[0] != oppAnteID {
			t.Fatalf("targets = %v, want [%v]", got.Targets, oppAnteID)
		}
	default:
		t.Fatal("Select should submit the previewed ante card")
	}
}

func TestAnteTargetEscapeCancelsTargeting(t *testing.T) {
	s, action, responses, _, _ := newAnteTargetScreen()
	s.enterTargetingMode(action.CardID, action.CardName, []interactive.ActionOption{action})

	s.handleEscape()
	if s.isChoosingAnteTarget() || s.targetingCardID != uuid.Nil() {
		t.Fatal("escape should cancel ante targeting")
	}
	if len(responses) != 0 {
		t.Fatal("escape must not submit an action")
	}
}

func TestDarkpactEngineToDuelScreenAnteSelectorFlow(t *testing.T) {
	human, responses := newTestHuman()
	opp := mage.NewBasePlayer("Conjurer")

	yourAnte, err := mage.CreateCard("Grizzly Bears")
	if err != nil {
		t.Fatal(err)
	}
	yourAnte.SetOwner(human.PlayerID())
	libraryTop, err := mage.CreateCard("Island")
	if err != nil {
		t.Fatal(err)
	}
	libraryTop.SetOwner(human.PlayerID())
	human.AddToLibrary(yourAnte)
	human.AddToLibrary(libraryTop)

	oppAnte, err := mage.CreateCard("Black Lotus")
	if err != nil {
		t.Fatal(err)
	}
	oppAnte.SetOwner(opp.PlayerID())
	opp.AddToLibrary(oppAnte)

	g, err := mage.NewGameWithAnte(human, opp, []*mage.Card{yourAnte}, []*mage.Card{oppAnte})
	if err != nil {
		t.Fatal(err)
	}

	darkpact, err := mage.CreateCard("Darkpact")
	if err != nil {
		t.Fatal(err)
	}
	darkpact.SetOwner(human.PlayerID())
	human.AddToHand(darkpact)
	human.ManaPool().Add(core.Black, 3)
	g.SetStep(core.PrecombatMain)

	msg := &interactive.GameMsg{
		State:   interactive.SnapshotGameState(g, 0),
		Prompt:  interactive.PromptMainPhaseAction,
		Options: interactive.GetAvailableActions(g, human.PlayerID()),
	}
	s := &DuelScreen{
		human:    human,
		self:     &duelPlayer{name: "You"},
		opponent: &duelPlayer{name: "Conjurer"},
		lastMsg:  msg,
	}
	s.refreshCardActions()
	s.performCardAction(darkpact.ID(), "Darkpact")

	if !s.isChoosingAnteTarget() {
		t.Fatal("casting Darkpact should open the ante target chooser")
	}
	cards := s.anteTargetCards()
	if len(cards) != 2 {
		t.Fatalf("ante chooser has %d cards, want 2", len(cards))
	}
	layout := s.zoneSelector.layout(1024, 768, len(cards))
	for i, card := range cards {
		if card.id == oppAnte.ID() {
			s.updateAnteTargetSelector(1024, 768, selectorClick(layout.cardBounds(i)))
			break
		}
	}
	select {
	case got := <-responses:
		if got.Type != interactive.ActionCastSpell || got.CardID != darkpact.ID() || len(got.Targets) != 1 || got.Targets[0] != oppAnte.ID() {
			t.Fatalf("submitted action = %+v, want Darkpact targeting Black Lotus", got)
		}
	default:
		t.Fatal("expected Darkpact cast action to be submitted")
	}
}

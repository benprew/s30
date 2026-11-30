package duel

import (
	"fmt"
	"image"
	"testing"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage"
	"github.com/benprew/mage-go/pkg/mage/interactive"
)

func selectorClick(rect image.Rectangle) selectorInput {
	point := rect.Min.Add(rect.Size().Div(2))
	return selectorInput{position: point, click: func(bounds image.Rectangle) bool { return point.In(bounds) }}
}

func selectorTap(rect image.Rectangle) selectorInput {
	in := selectorClick(rect)
	in.touch = true
	return in
}

func newTestHuman() (*interactive.HumanPlayer, chan interactive.PriorityAction) {
	fromTUI := make(chan interactive.PriorityAction, 1)
	h := interactive.NewHumanPlayerWithChannels(
		"You",
		make(chan interactive.GameMsg, 1),
		fromTUI,
		make(chan interactive.ChoiceRequest, 1),
		make(chan interactive.ChoiceResponse, 1),
	)
	return h, fromTUI
}

func newStackTargetScreen(count int) (*DuelScreen, interactive.ActionOption, chan interactive.PriorityAction) {
	human, responses := newTestHuman()
	action := interactive.ActionOption{
		Type: interactive.ActionCastSpell, CardID: uuid.New(),
		CardName: "Test action", NeedsTarget: true, TargetType: mage.TargetSpellOnStack(),
	}
	state := &interactive.GameState{}
	for i := range count {
		id := uuid.New()
		action.ValidTargets = append(action.ValidTargets, id)
		controller := "You"
		if i%2 == 1 {
			controller = "Enemy"
		}
		state.StackItems = append(state.StackItems, interactive.StackItemState{
			ID: id.String(), Name: fmt.Sprintf("Stack spell %d", i), Controller: controller,
		})
	}
	s := &DuelScreen{human: human, lastMsg: &interactive.GameMsg{State: state}}
	return s, action, responses
}

func TestStackTargetGroupsSameNameSpells(t *testing.T) {
	s, action, responses := newStackTargetScreen(4)
	items := s.lastMsg.State.StackItems
	items[0].Name, items[2].Name, items[3].Name = "Fireball", "Fireball", "Fireball"
	items[0].Controller = "Enemy"
	items[0].XValue, items[2].XValue = 1, 4
	items[0].Targets = []string{"You"}
	action.ValidTargets = action.ValidTargets[:3]
	action.NeedsX = true
	action.XTargetOptions = []mage.SpellTargetOption{
		{XValue: 2, Candidates: [][]uuid.UUID{{action.ValidTargets[0]}}},
		{XValue: 5, Candidates: [][]uuid.UUID{{action.ValidTargets[2]}}},
	}
	s.enterTargetingMode(action.CardID, action.CardName, []interactive.ActionOption{action})
	cards := s.stackTargetCards()
	if len(cards) != 2 || cards[0].id != action.ValidTargets[2] || cards[0].copyCount() != 2 {
		t.Fatalf("expected two groups with the top Fireball first, got %v", cards)
	}
	firstCast := cards[0].copyAt(1)
	if firstCast.id != action.ValidTargets[0] || firstCast.detail != "Enemy · Stack 4 · X = 1" || firstCast.note != "Targets You" {
		t.Fatalf("earlier Fireball lost its stack details: %+v", firstCast)
	}
	layout := s.zoneSelector.layout(1024, 768, len(cards))
	s.updateStackTargetSelector(1024, 768, selectorClick(layout.cardBounds(0)))
	_, next := layout.copyBounds(true)
	s.updateStackTargetSelector(1024, 768, selectorClick(next))
	if s.zoneSelector.previewID != firstCast.id || len(responses) != 0 {
		t.Fatal("choosing a copy should magnify it before submitting a target")
	}
	s.updateStackTargetSelector(1024, 768, selectorClick(layout.selectBounds()))
	select {
	case got := <-responses:
		if len(got.Targets) != 1 || got.Targets[0] != firstCast.id || got.XValue != 2 {
			t.Fatalf("submitted action = %+v, want the earlier Fireball at X = 2", got)
		}
	default:
		t.Fatal("Select should submit the previewed copy")
	}
}

func TestStackTargetChooserSelectsLegalSpell(t *testing.T) {
	s, action, responses := newStackTargetScreen(2)
	s.lastMsg.State.StackItems = append(s.lastMsg.State.StackItems,
		interactive.StackItemState{ID: uuid.New().String(), Name: "Invalid target"})
	s.enterTargetingMode(action.CardID, action.CardName, []interactive.ActionOption{action})
	if !s.isChoosingStackTarget() {
		t.Fatal("expected the stack target chooser")
	}
	cards := s.stackTargetCards()
	layout := s.zoneSelector.layout(1024, 768, len(cards))
	if len(cards) != 2 || layout.maxScroll != 0 {
		t.Fatalf("layout has %d cards and %d scrollable rows", len(cards), layout.maxScroll)
	}
	want := cards[1].id
	click := selectorClick(layout.cardBounds(1))
	s.updateStackTargetSelector(1024, 768, selectorInput{position: click.position})
	if s.zoneSelector.previewID != want || len(responses) != 0 {
		t.Fatal("hover should magnify the spell without submitting it")
	}
	s.updateStackTargetSelector(1024, 768, click)
	select {
	case got := <-responses:
		if len(got.Targets) != 1 || got.Targets[0] != want {
			t.Fatalf("targets = %v, want [%v]", got.Targets, want)
		}
	default:
		t.Fatal("expected the selected action")
	}
	if s.isChoosingStackTarget() || s.targetingCardID != uuid.Nil() {
		t.Fatal("chooser should close after selection")
	}
}

func TestStackTargetTouchRequiresConfirmation(t *testing.T) {
	s, action, responses := newStackTargetScreen(2)
	s.enterTargetingMode(action.CardID, action.CardName, []interactive.ActionOption{action})
	cards := s.stackTargetCards()
	layout := s.zoneSelector.layout(1024, 768, len(cards))
	button := layout.selectBounds()
	if !button.In(layout.previewBounds) {
		t.Fatalf("Select button %v must fit inside preview %v", button, layout.previewBounds)
	}
	s.updateStackTargetSelector(1024, 768, selectorTap(button))
	first := selectorTap(layout.cardBounds(0))
	s.updateStackTargetSelector(1024, 768, first)
	s.updateStackTargetSelector(1024, 768, selectorTap(layout.cardBounds(1)))
	s.updateStackTargetSelector(1024, 768, selectorInput{position: first.position})
	if len(responses) != 0 || !s.isChoosingStackTarget() || s.zoneSelector.previewID != cards[1].id {
		t.Fatal("card taps should change the preview and wait for confirmation")
	}
	s.updateStackTargetSelector(1024, 768, selectorTap(button))
	select {
	case got := <-responses:
		if len(got.Targets) != 1 || got.Targets[0] != cards[1].id {
			t.Fatalf("targets = %v, want the spell in the preview", got.Targets)
		}
	default:
		t.Fatal("Select should submit the previewed spell")
	}
}

func TestStackTargetSelectionUsesEngineX(t *testing.T) {
	cases := []struct {
		name string
		x    int
	}{
		{name: "zero", x: 0},
		{name: "three", x: 3},
		{name: "five", x: 5},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, action, responses := newStackTargetScreen(len(cases) + 1)
			action.NeedsX = true
			action.ValidTargets = action.ValidTargets[:len(cases)]
			for j, option := range cases {
				action.XTargetOptions = append(action.XTargetOptions, mage.SpellTargetOption{
					XValue:     option.x,
					Candidates: [][]uuid.UUID{{action.ValidTargets[j]}},
				})
			}
			s.cardActions = map[uuid.UUID][]interactive.ActionOption{action.CardID: {action}}
			s.performCardAction(action.CardID, action.CardName)
			if s.isChoosingX() || !s.isChoosingStackTarget() {
				t.Fatal("the stack target chooser must open when the target determines X")
			}
			cards := s.stackTargetCards()
			if len(cards) != len(action.ValidTargets) {
				t.Fatalf("chooser has %d cards, want %d", len(cards), len(action.ValidTargets))
			}
			target := action.ValidTargets[i]
			layout := s.zoneSelector.layout(1024, 768, len(cards))
			for i, card := range cards {
				if card.id == target {
					s.updateStackTargetSelector(1024, 768, selectorClick(layout.cardBounds(i)))
					break
				}
			}
			select {
			case got := <-responses:
				if got.Type != action.Type || got.CardID != action.CardID || got.XValue != tc.x || len(got.Targets) != 1 || got.Targets[0] != target {
					t.Fatalf("unexpected cast action: %+v", got)
				}
			default:
				t.Fatal("stack target selection did not submit the cast")
			}
		})
	}
}

func TestStackTargetChooserPagesAndCancels(t *testing.T) {
	s, action, responses := newStackTargetScreen(50)
	s.enterTargetingMode(action.CardID, action.CardName, []interactive.ActionOption{action})
	s.xChosenValue = 3
	cards := s.stackTargetCards()
	first := s.zoneSelector.layout(1024, 768, len(cards))
	if first.maxScroll == 0 {
		t.Fatal("expected multiple pages")
	}
	if first.end-first.first != 36 {
		t.Fatalf("first view has %d stack targets, want 36", first.end-first.first)
	}
	_, next := duelPageButtonBounds(first.centerX, 768)
	s.updateStackTargetSelector(1024, 768, selectorClick(next))
	second := s.zoneSelector.layout(1024, 768, len(cards))
	if second.first <= first.first || second.end != len(cards) || second.previewBounds != first.previewBounds {
		t.Fatal("next page should reveal the last stack target in the same grid")
	}
	s.handleEscape()
	if s.isChoosingStackTarget() || s.targetingCardID != uuid.Nil() {
		t.Fatal("Escape should cancel stack targeting")
	}
	if s.xChosenValue != 0 {
		t.Fatal("cancel should clear the chosen X value")
	}
	select {
	case got := <-responses:
		t.Fatalf("cancel sent an action: %v", got)
	default:
	}
}

func TestAutoTargetStackSpellUsesLegalTargetsWithoutCardNames(t *testing.T) {
	s := &DuelScreen{}
	id := uuid.New()
	opt := interactive.ActionOption{TargetType: mage.TargetSpellOnStack(), ValidTargets: []uuid.UUID{id}}
	if got, ok := s.autoTargetStackSpell(opt); !ok || got != id {
		t.Fatalf("auto target = %v, %v", got, ok)
	}
	opt.ValidTargets = append(opt.ValidTargets, uuid.New())
	if _, ok := s.autoTargetStackSpell(opt); ok {
		t.Fatal("multiple legal targets require a choice")
	}
	opt.ValidTargets = nil
	if _, ok := s.autoTargetStackSpell(opt); ok {
		t.Fatal("no legal targets must not produce an automatic target")
	}
	opt.TargetType = mage.TargetCreature()
	opt.ValidTargets = []uuid.UUID{id}
	if _, ok := s.autoTargetStackSpell(opt); ok {
		t.Fatal("non-stack targets must use their existing selection flow")
	}
}

func TestStackTargetActionPaths(t *testing.T) {
	for _, targets := range []struct {
		name       string
		start, end int
	}{
		{"one legal spell you control", 0, 1},
		{"one legal opponent spell", 1, 2},
		{"two legal spells", 0, 2},
	} {
		for _, path := range []string{"cast", "activate", "choose ability", "choose X"} {
			t.Run(path+"/"+targets.name, func(t *testing.T) {
				s, action, responses := newStackTargetScreen(2)
				action.ValidTargets = action.ValidTargets[targets.start:targets.end]
				xValue := 0
				switch path {
				case "cast":
					s.cardActions = map[uuid.UUID][]interactive.ActionOption{action.CardID: {action}}
					s.performCardAction(action.CardID, action.CardName)
				case "activate", "choose ability":
					action.Type = interactive.ActionActivateAbility
					action.PermanentID = uuid.New()
					action.CardID = uuid.Nil()
					action.AbilityIndex = 2
					if path == "activate" {
						s.cardActions = map[uuid.UUID][]interactive.ActionOption{action.PermanentID: {action}}
						s.performCardAction(action.PermanentID, action.CardName)
					} else {
						s.abilityChoosingActions = []interactive.ActionOption{action}
						s.selectAbility(0)
					}
				case "choose X":
					action.NeedsX = true
					s.xChoosingActions = []interactive.ActionOption{action}
					xValue = 3
					s.selectXValue(xValue)
				}

				want := action.ValidTargets[0]
				if len(action.ValidTargets) > 1 {
					if !s.isChoosingStackTarget() {
						t.Fatal("multiple legal targets should open the chooser")
					}
					cards := s.stackTargetCards()
					if len(cards) != len(action.ValidTargets) {
						t.Fatalf("chooser has %d cards, want %d", len(cards), len(action.ValidTargets))
					}
					want = cards[0].id
					layout := s.zoneSelector.layout(1024, 768, len(cards))
					s.updateStackTargetSelector(1024, 768, selectorClick(layout.cardBounds(0)))
				}
				if s.targetingCardID != uuid.Nil() {
					t.Fatal("target selection should be complete")
				}
				select {
				case got := <-responses:
					if got.Type != action.Type || got.CardID != action.CardID ||
						got.PermanentID != action.PermanentID || got.AbilityIndex != action.AbilityIndex {
						t.Fatalf("unexpected action: %+v", got)
					}
					if len(got.Targets) != 1 || got.Targets[0] != want {
						t.Fatalf("targets = %v, want [%v]", got.Targets, want)
					}
					if got.XValue != xValue {
						t.Fatalf("X = %d, want %d", got.XValue, xValue)
					}
				default:
					t.Fatal("expected an action with a stack target")
				}
			})
		}
	}
}

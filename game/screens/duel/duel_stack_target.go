package duel

import (
	"fmt"
	"strings"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage"
	"github.com/hajimehoshi/ebiten/v2"
)

func (s *DuelScreen) isChoosingStackTarget() bool {
	_, ok := s.targetingAction.TargetType.(*mage.SpellOnStackTarget)
	return s.targetingCardID != uuid.Nil() && ok
}

func (s *DuelScreen) stackTargetCards() []selectorCard {
	if s.lastMsg == nil || s.lastMsg.State == nil {
		return nil
	}
	var cards []selectorCard
	items := s.lastMsg.State.StackItems
	for i := len(items) - 1; i >= 0; i-- {
		item := items[i]
		id, err := uuid.Parse(item.ID)
		if err != nil || item.IsAbility {
			continue
		}
		if _, ok := s.targetingActions[id]; ok {
			card := s.selectorCard(item.Name, id)
			card.detail = fmt.Sprintf("Stack %d", len(items)-i)
			if item.Controller != "" {
				card.detail = item.Controller + " · " + card.detail
			}
			if item.XValue > 0 || (card.card != nil && strings.Contains(card.card.ManaCost, "{X}")) {
				card.detail += fmt.Sprintf(" · X = %d", item.XValue)
			}
			if len(item.Targets) > 0 {
				card.note = "Targets " + strings.Join(item.Targets, ", ")
			}
			cards = append(cards, card)
		}
	}
	return groupSelectorCards(cards)
}

func (s *DuelScreen) stackTargetSelectorView() cardSelectorView {
	title := "Choose a spell on the stack"
	if name := s.targetingAction.CardName; name != "" {
		title = s.targetingPrompt(name)
	}
	return cardSelectorView{
		title:      title,
		cards:      s.stackTargetCards(),
		selectable: true,
	}
}

func (s *DuelScreen) updateStackTargetSelector(W, H int, in selectorInput) {
	if res := s.zoneSelector.update(W, H, s.stackTargetSelectorView(), in); res.selected {
		s.playSelectorClick()
		s.selectZoneTarget(res.copy.id)
	}
}

func (s *DuelScreen) drawStackTargetView(screen *ebiten.Image, W, H int) {
	s.drawCardSelector(screen, W, H, s.stackTargetSelectorView(), s.zoneSelector)
}

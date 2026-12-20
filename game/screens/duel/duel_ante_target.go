package duel

import (
	"slices"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage/interactive"
	"github.com/hajimehoshi/ebiten/v2"
)

func (s *DuelScreen) hasAnteTargets(cards []interactive.CardState) bool {
	return s.targetingCardID != uuid.Nil() && slices.ContainsFunc(cards, func(card interactive.CardState) bool {
		_, legal := s.targetingActions[card.ID]
		return legal
	})
}

func (s *DuelScreen) isChoosingAnteTarget() bool {
	if s.targetingCardID == uuid.Nil() || s.lastMsg == nil || s.lastMsg.State == nil {
		return false
	}
	return s.hasAnteTargets(s.lastMsg.State.Opponent.Ante) || s.hasAnteTargets(s.lastMsg.State.You.Ante)
}

func (s *DuelScreen) anteLabel(isSelf bool, ps interactive.PlayerState) string {
	if isSelf {
		return "Your ante"
	}
	name := ps.Name
	if s.opponent != nil && s.opponent.name != "" {
		name = s.opponent.name
	}
	if name == "" {
		return "Opponent's ante"
	}
	return name + "'s ante"
}

func (s *DuelScreen) anteTargetCards() []selectorCard {
	if s.lastMsg == nil || s.lastMsg.State == nil {
		return nil
	}
	var cards []selectorCard
	players := []struct {
		isSelf bool
		state  interactive.PlayerState
	}{
		{isSelf: false, state: s.lastMsg.State.Opponent},
		{isSelf: true, state: s.lastMsg.State.You},
	}
	for _, player := range players {
		detail := s.anteLabel(player.isSelf, player.state)
		for _, item := range player.state.Ante {
			if _, legal := s.targetingActions[item.ID]; !legal {
				continue
			}
			card := s.selectorCard(item.Name, item.ID)
			card.detail = detail
			card.selected = s.targetSelected(item.ID)
			cards = append(cards, card)
		}
	}
	return groupSelectorCards(cards)
}

func (s *DuelScreen) anteTargetSelectorView() cardSelectorView {
	title := "Choose a card in the ante"
	if name := s.targetingAction.CardName; name != "" {
		title = s.targetingPrompt(name)
	}
	doneLabel := ""
	if s.canConfirmZoneTargets(true) {
		doneLabel = "Done"
	}
	return cardSelectorView{
		title:      title,
		cards:      s.anteTargetCards(),
		selectable: true,
		doneLabel:  doneLabel,
	}
}

func (s *DuelScreen) updateAnteTargetSelector(W, H int, in selectorInput) {
	res := s.zoneSelector.update(W, H, s.anteTargetSelectorView(), in)
	switch {
	case res.selected:
		s.playSelectorClick()
		s.selectZoneTarget(res.copy.id)
	case res.done:
		s.playSelectorClick()
		if s.submitTargetingAction() {
			s.exitTargetingMode()
		}
	}
}

func (s *DuelScreen) drawAnteTargetView(screen *ebiten.Image, W, H int) {
	s.drawCardSelector(screen, W, H, s.anteTargetSelectorView(), s.zoneSelector)
}

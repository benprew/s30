package duel

import (
	"fmt"
	"slices"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage/interactive"
	"github.com/hajimehoshi/ebiten/v2"
)

func (s *DuelScreen) isViewingGraveyard() bool {
	return s.viewingGraveyard != nil || s.viewingAllGraveyards
}

func (s *DuelScreen) closeGraveyardView() {
	s.viewingGraveyard = nil
	s.viewingAllGraveyards = false
	s.selectingGraveyard = false
	s.zoneSelector = cardSelector{}
}

func (s *DuelScreen) hasGraveyardTargets(cards []interactive.CardState) bool {
	return s.targetingCardID != uuid.Nil() && slices.ContainsFunc(cards, func(card interactive.CardState) bool {
		_, legal := s.targetingActions[card.ID]
		return legal
	})
}

func (s *DuelScreen) displayedGraveyardPlayers() []*duelPlayer {
	if s.viewingAllGraveyards {
		return []*duelPlayer{s.opponent, s.self}
	}
	if s.viewingGraveyard != nil {
		return []*duelPlayer{s.viewingGraveyard}
	}
	return nil
}

func (s *DuelScreen) graveyardName(player *duelPlayer) string {
	if player == s.self {
		return "Your graveyard"
	}
	return player.name + "'s graveyard"
}

func (s *DuelScreen) graveyardSelectorCards() ([]selectorCard, bool) {
	var cards []selectorCard
	targeting := s.selectingGraveyard
	for _, player := range s.displayedGraveyardPlayers() {
		ps := s.playerState(player)
		if ps == nil || len(ps.Graveyard) == 0 {
			continue
		}
		detail := ""
		if s.viewingAllGraveyards {
			detail = s.graveyardName(player)
		}
		for _, item := range ps.Graveyard {
			if _, legal := s.targetingActions[item.ID]; targeting && !legal {
				continue
			}
			card := s.selectorCard(item.Name, item.ID)
			card.detail = detail
			card.selected = targeting && s.targetSelected(item.ID)
			cards = append(cards, card)
		}
	}
	return groupSelectorCards(cards), targeting
}

func (s *DuelScreen) graveyardSelectorView() cardSelectorView {
	cards, targeting := s.graveyardSelectorCards()
	count := 0
	for _, card := range cards {
		count += card.copyCount()
	}
	var title string
	switch {
	case targeting:
		title = "Choose a card from the graveyard"
		if name := s.targetingAction.CardName; name != "" {
			title = s.targetingPrompt(name)
		}
	case s.viewingAllGraveyards:
		title = fmt.Sprintf("Graveyards (%d)", count)
	default:
		title = fmt.Sprintf("%s (%d)", s.graveyardName(s.viewingGraveyard), count)
	}
	doneLabel := ""
	if s.canConfirmGraveyardTargets(targeting) {
		doneLabel = "Done"
	}
	return cardSelectorView{
		title:        title,
		cards:        cards,
		selectable:   targeting,
		doneLabel:    doneLabel,
		closeOutside: !targeting,
	}
}

func (s *DuelScreen) drawGraveyardView(screen *ebiten.Image, W, H int) {
	s.drawCardSelector(screen, W, H, s.graveyardSelectorView(), s.zoneSelector)
}

func (s *DuelScreen) updateGraveyardSelector(W, H int, in selectorInput) {
	res := s.zoneSelector.update(W, H, s.graveyardSelectorView(), in)
	switch {
	case res.selected:
		s.playSelectorClick()
		s.selectZoneTarget(res.copy.id)
	case res.done:
		s.playSelectorClick()
		if s.submitTargetingAction() {
			s.exitTargetingMode()
		}
	case res.closed:
		s.closeGraveyardView()
	}
}

func (s *DuelScreen) canConfirmGraveyardTargets(targeting bool) bool {
	minTargets, maxTargets := s.targetBounds()
	return targeting && (minTargets != 1 || maxTargets != 1) && s.targetSelectionComplete()
}

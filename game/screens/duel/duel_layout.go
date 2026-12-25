package duel

import (
	"image"

	"github.com/benprew/s30/game/domain"
	"github.com/benprew/s30/game/ui/screenui"
)

const (
	widescreenMinW = 1200
	doneBtnW       = 180
	doneBtnH       = 66
	doneBtnY       = 356
	msgBarH        = 30
	handTopY       = 656
	handToggleW    = 116
	handToggleH    = 48
)

type duelLayout struct {
	previewRect                 image.Rectangle
	previewView                 domain.CardView
	boardX, boardW              int
	handX, phaseX, lifeX        int
	doneRect, msgRect           image.Rectangle
	handRect, handToggleRect    image.Rectangle
	oppGraveyard, selfGraveyard image.Point
	oppMana, selfMana           image.Point
}

func computeDuelLayout(width int) duelLayout {
	const phaseWidth = 41
	const gap = 2
	const rightPad = 10
	width = max(width, screenui.BaseScreenW)
	l := duelLayout{
		handX:         width - domain.CardArtWidth - 17,
		phaseX:        duelBoardX - phaseWidth - gap,
		previewRect:   image.Rect(cardPreviewX, cardPreviewY, cardPreviewX+domain.CardFullWidth, cardPreviewY+domain.CardFullHeight),
		previewView:   domain.CardViewFull,
		oppGraveyard:  image.Pt(graveyardX, graveyardOpponentY),
		selfGraveyard: image.Pt(graveyardX, graveyardSelfY),
		oppMana:       image.Pt(120, 0),
		selfMana:      image.Pt(120, 580),
	}
	if width >= widescreenMinW {
		// Stack the sidebar vertically and let the preview use the space left by a full board.
		const leftPad, previewGap, sidebarWidth = 4, 6, 130
		const reserved = leftPad + previewGap + sidebarWidth + gap + phaseWidth + gap + duelBoardW + rightPad
		w := min(width-reserved, 460)
		h := w * domain.CardFullHeight / domain.CardFullWidth
		y := (screenui.BaseScreenH - h) / 2
		l.previewRect = image.Rect(leftPad, y, leftPad+w, y+h)
		l.previewView = domain.CardViewLarge
		l.lifeX = l.previewRect.Max.X + previewGap
		l.oppGraveyard = image.Pt(l.lifeX+10, 98)
		l.selfGraveyard = image.Pt(l.lifeX+10, 574)
		l.oppMana = image.Pt(l.lifeX, 195)
		l.selfMana = image.Pt(l.lifeX, 385)
		l.phaseX = l.lifeX + sidebarWidth + gap
	}
	l.boardX = l.phaseX + phaseWidth + gap
	l.boardW = width - l.boardX - rightPad
	rightEdge := l.handX + domain.CardArtWidth
	l.doneRect = image.Rect(rightEdge-doneBtnW, doneBtnY, rightEdge, doneBtnY+doneBtnH)
	l.msgRect = image.Rect(l.boardX+4, duelMsgY, l.doneRect.Min.X-8, duelMsgY+msgBarH)
	l.handToggleRect = image.Rect(rightEdge-handToggleW, duelScreenH-handToggleH-10, rightEdge, duelScreenH-10)
	l.handRect = image.Rect(l.boardX+12, handTopY, l.handToggleRect.Min.X-10, duelScreenH)
	return l
}

func (s *DuelScreen) currentLayout() duelLayout {
	if s.layout.boardW == 0 {
		return computeDuelLayout(screenui.BaseScreenW)
	}
	return s.layout
}

func (s *DuelScreen) syncLayout(width int) {
	s.layout = computeDuelLayout(width)
	if s.self != nil {
		s.self.handX = s.layout.handX
	}
	if s.opponent != nil {
		s.opponent.handX = s.layout.handX
	}
}

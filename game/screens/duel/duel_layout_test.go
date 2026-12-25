package duel

import (
	"image"
	"testing"
	"time"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage/interactive"
	"github.com/benprew/s30/game/domain"
)

func TestComputeDuelLayout(t *testing.T) {
	classic := computeDuelLayout(1024)
	if classic.boardX != duelBoardX || classic.boardW != duelBoardW || classic.handX != duelHandX {
		t.Fatalf("classic 4:3 layout mismatch: %+v", classic)
	}
	for _, tc := range []struct {
		width int
		size  image.Point
		view  domain.CardView
	}{
		{1024, image.Pt(245, 342), domain.CardViewFull},
		{1199, image.Pt(245, 342), domain.CardViewFull},
		{1200, image.Pt(284, 396), domain.CardViewLarge},
		{1366, image.Pt(450, 628), domain.CardViewLarge},
		{1707, image.Pt(460, 642), domain.CardViewLarge},
	} {
		l := computeDuelLayout(tc.width)
		if l.previewView != tc.view || l.previewRect.Size() != tc.size {
			t.Errorf("width %d: preview %v, view %v", tc.width, l.previewRect, l.previewView)
		}
		if l.boardW < duelBoardW || l.boardX+l.boardW != tc.width-10 || l.handX+domain.CardArtWidth != tc.width-17 {
			t.Errorf("width %d: bad board geometry %+v", tc.width, l)
		}
		if tc.view == domain.CardViewLarge && l.previewRect.Max.X >= l.lifeX {
			t.Errorf("width %d: preview overlaps sidebar", tc.width)
		}
		if l.doneRect.Dx() != doneBtnW || l.doneRect.Dy() != doneBtnH {
			t.Errorf("width %d: doneRect size %v, want %dx%d", tc.width, l.doneRect.Size(), doneBtnW, doneBtnH)
		}
		if l.doneRect.Max.X != l.handX+domain.CardArtWidth {
			t.Errorf("width %d: doneRect right %d, want hand right %d", tc.width, l.doneRect.Max.X, l.handX+domain.CardArtWidth)
		}
		if l.msgRect.Min.X < l.boardX || l.msgRect.Max.X >= l.doneRect.Min.X {
			t.Errorf("width %d: msgRect %v overlaps board or doneRect %v", tc.width, l.msgRect, l.doneRect)
		}
		if l.handToggleRect.Max.X != l.handX+domain.CardArtWidth || l.handToggleRect.Dx() != handToggleW || l.handToggleRect.Dy() != handToggleH {
			t.Errorf("width %d: unexpected handToggleRect %v", tc.width, l.handToggleRect)
		}
		if l.handRect.Min.X < l.boardX || l.handRect.Max.X >= l.handToggleRect.Min.X || l.handRect.Min.Y != handTopY {
			t.Errorf("width %d: unexpected handRect %v", tc.width, l.handRect)
		}
	}
}

func TestPlayerSpellTargetsFollowLifeCounters(t *testing.T) {
	state := &interactive.GameState{}
	state.You.ID, state.Opponent.ID = uuid.New(), uuid.New()
	s := &DuelScreen{self: &duelPlayer{}, opponent: &duelPlayer{}, lastMsg: &interactive.GameMsg{State: state}}
	for _, width := range []int{1024, 1366, 1707, 1024} {
		s.syncLayout(width)
		for id, y := range map[uuid.UUID]int{state.You.ID: 703, state.Opponent.ID: 32} {
			x, gotY, ok := s.targetPosition(id)
			if !ok || x != float32(s.layout.lifeX+30) || gotY != float32(y) {
				t.Errorf("width %d: target (%v,%v), want (%d,%d)", width, x, gotY, s.layout.lifeX+30, y)
			}
		}
	}
}

func TestSpellAnimationUsesWidePreview(t *testing.T) {
	start := time.Unix(0, 0)
	anim := newSpellCastAnimation(uuid.New(), "Lightning Bolt", image.Rect(1000, 400, 1147, 529), start)
	rect := computeDuelLayout(1680).previewRect
	held := anim.frame(start.Add(spellAnimationMoveDuration), rect)
	if held.bounds != rectangleAnimationBounds(rect) {
		t.Fatalf("spell animation bounds = %+v, want %v", held.bounds, rect)
	}
}

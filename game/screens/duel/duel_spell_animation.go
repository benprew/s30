package duel

import (
	"image"
	"math"
	"sort"
	"time"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage/interactive"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/tanema/gween"
	"github.com/tanema/gween/ease"
)

const (
	spellAnimationMoveDuration = 300 * time.Millisecond
	spellAnimationHoldDuration = 200 * time.Millisecond
)

type spellAnimationBounds struct {
	x      float64
	y      float64
	width  float64
	height float64
}

type spellAnimationFrame struct {
	bounds   spellAnimationBounds
	complete bool
}

type spellCastAnimation struct {
	id          uuid.UUID
	name        string
	controller  string
	startedAt   time.Time
	source      image.Rectangle
	destination image.Rectangle
	resolvedAt  time.Time
	resolved    bool
	enterTween  *gween.Tween
	exitTween   *gween.Tween
}

func newSpellCastAnimation(id uuid.UUID, name string, source image.Rectangle, now time.Time) *spellCastAnimation {
	return &spellCastAnimation{
		id:         id,
		name:       name,
		startedAt:  now,
		source:     source,
		enterTween: gween.New(0, 1, float32(spellAnimationMoveDuration), ease.OutCubic),
		exitTween:  gween.New(0, 1, float32(spellAnimationMoveDuration), ease.OutCubic),
	}
}

func (a *spellCastAnimation) resolve(destination image.Rectangle, now time.Time) {
	a.destination = destination
	a.resolvedAt = maxTime(now, a.startedAt.Add(spellAnimationMoveDuration+spellAnimationHoldDuration))
	a.resolved = true
}

func (a *spellCastAnimation) frame(now time.Time, magnifierRect image.Rectangle) spellAnimationFrame {
	magnifier := rectangleAnimationBounds(magnifierRect)
	source := rectangleAnimationBounds(a.source)

	enterElapsed := max(now.Sub(a.startedAt), 0)
	enterProgress, _ := a.enterTween.Set(float32(enterElapsed))
	if enterElapsed < spellAnimationMoveDuration {
		return spellAnimationFrame{bounds: interpolateSpellBounds(source, magnifier, float64(enterProgress))}
	}
	if !a.resolved || now.Before(a.resolvedAt) {
		return spellAnimationFrame{bounds: magnifier}
	}

	exitElapsed := max(now.Sub(a.resolvedAt), 0)
	exitProgress, complete := a.exitTween.Set(float32(exitElapsed))
	destination := rectangleAnimationBounds(a.destination)
	return spellAnimationFrame{
		bounds:   interpolateSpellBounds(magnifier, destination, float64(exitProgress)),
		complete: complete,
	}
}

func rectangleAnimationBounds(bounds image.Rectangle) spellAnimationBounds {
	return spellAnimationBounds{
		x:      float64(bounds.Min.X),
		y:      float64(bounds.Min.Y),
		width:  float64(bounds.Dx()),
		height: float64(bounds.Dy()),
	}
}

func interpolateSpellBounds(from, to spellAnimationBounds, progress float64) spellAnimationBounds {
	return spellAnimationBounds{
		x:      from.x + (to.x-from.x)*progress,
		y:      from.y + (to.y-from.y)*progress,
		width:  from.width + (to.width-from.width)*progress,
		height: from.height + (to.height-from.height)*progress,
	}
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

func (s *DuelScreen) syncSpellAnimations(prev, cur *interactive.GameMsg, now time.Time) {
	if cur == nil || cur.State == nil {
		return
	}
	if s.spellAnimations == nil {
		s.spellAnimations = make(map[uuid.UUID]*spellCastAnimation)
	}

	previousStack := stackItemIDs(prev)
	for _, item := range cur.State.StackItems {
		if item.IsAbility {
			continue
		}
		id, err := uuid.Parse(item.ID)
		if err != nil || previousStack[id] || s.spellAnimations[id] != nil {
			continue
		}
		animation := newSpellCastAnimation(id, item.Name, s.spellAnimationSource(prev, item, id), now)
		animation.controller = item.Controller
		s.spellAnimations[id] = animation
	}

	currentStack := stackItemIDs(cur)
	for id, animation := range s.spellAnimations {
		if animation.resolved || currentStack[id] {
			continue
		}
		animation.resolve(s.spellAnimationDestination(cur.State, animation), now)
	}
}

func stackItemIDs(msg *interactive.GameMsg) map[uuid.UUID]bool {
	ids := make(map[uuid.UUID]bool)
	if msg == nil || msg.State == nil {
		return ids
	}
	for _, item := range msg.State.StackItems {
		if id, err := uuid.Parse(item.ID); err == nil {
			ids[id] = true
		}
	}
	return ids
}

func (s *DuelScreen) spellAnimationSource(prev *interactive.GameMsg, item interactive.StackItemState, id uuid.UUID) image.Rectangle {
	if item.Controller == "You" {
		if prev != nil && prev.State != nil {
			hand := handDisplayOrder(prev.State.You.Hand)
			if index := handIndexByID(hand, id); index >= 0 {
				return s.selfHandCardRect(index, len(hand))
			}
		}
		tray := s.currentLayout().handRect
		x := tray.Min.X + max(0, (tray.Dx()-fieldCardW)/2)
		return image.Rect(x, tray.Min.Y, x+fieldCardW, tray.Min.Y+fieldCardH)
	}

	dp := s.opponent
	var hand []interactive.CardState
	if prev != nil && prev.State != nil {
		hand = handDisplayOrder(prev.State.Opponent.Hand)
	}

	width, height, panelHeight := fieldCardW, fieldCardH, 0
	panelX, panelY := s.currentLayout().handX, 384
	if dp != nil {
		panelX, panelY = dp.handX, dp.handY
		if dp.handBg != nil {
			width = dp.handBg.Bounds().Dx()
			panelHeight = dp.handBg.Bounds().Dy()
		}
	}
	y := panelY + panelHeight
	for index, card := range hand {
		if card.ID == id {
			y += index * handCardOverlap
			break
		}
	}
	return image.Rect(panelX, y, panelX+width, y+height)
}

func (s *DuelScreen) spellAnimationDestination(state *interactive.GameState, animation *spellCastAnimation) image.Rectangle {
	if bounds, ok := s.spellBattlefieldDestination(state, animation.id); ok {
		return bounds
	}
	for _, entry := range []struct {
		dp    *duelPlayer
		cards []interactive.CardState
	}{
		{s.self, state.You.Graveyard},
		{s.opponent, state.Opponent.Graveyard},
	} {
		for _, card := range entry.cards {
			if card.ID == animation.id {
				return s.graveyardBounds(entry.dp)
			}
		}
	}
	if animation.controller == "You" {
		return s.graveyardBounds(s.self)
	}
	return s.graveyardBounds(s.opponent)
}

func (s *DuelScreen) spellBattlefieldDestination(state *interactive.GameState, id uuid.UUID) (image.Rectangle, bool) {
	if s.cardPositions == nil {
		s.cardPositions = make(map[uuid.UUID]image.Point)
	}
	for _, entry := range []struct {
		dp    *duelPlayer
		state *interactive.PlayerState
	}{
		{s.self, &state.You},
		{s.opponent, &state.Opponent},
	} {
		for _, row := range allPermRows {
			perms := s.fieldPerms(entry.state, row)
			layout := s.fieldRowLayout(entry.dp, row, perms)
			for index, perm := range perms {
				pos := layout.position(index)
				s.cardPositions[perm.ID] = pos
				if perm.ID == id {
					return fieldPermanentBounds(perm, pos), true
				}
			}
		}
		for _, perm := range entry.state.Battlefield {
			if perm.ID != id || perm.AttachedTo == uuid.Nil() {
				continue
			}
			if host, ok := s.cardPositions[perm.AttachedTo]; ok {
				return image.Rect(host.X, host.Y-14, host.X+fieldCardW, host.Y+fieldCardH-14), true
			}
		}
	}
	return image.Rectangle{}, false
}

func (s *DuelScreen) spellIsAnimating(id uuid.UUID, now time.Time) bool {
	animation := s.spellAnimations[id]
	return animation != nil && !animation.frame(now, s.currentLayout().previewRect).complete
}

func (s *DuelScreen) pruneSpellAnimations(now time.Time) {
	for id, animation := range s.spellAnimations {
		if animation.frame(now, s.currentLayout().previewRect).complete {
			delete(s.spellAnimations, id)
		}
	}
}

func (s *DuelScreen) drawSpellAnimations(screen *ebiten.Image) {
	now := time.Now()
	animations := make([]*spellCastAnimation, 0, len(s.spellAnimations))
	for _, animation := range s.spellAnimations {
		animations = append(animations, animation)
	}
	sort.Slice(animations, func(i, j int) bool {
		return animations[i].startedAt.Before(animations[j].startedAt)
	})
	dl := s.currentLayout()
	for _, animation := range animations {
		frame := animation.frame(now, dl.previewRect)
		if frame.complete {
			continue
		}
		card := s.getDomainCard(animation.name)
		if card == nil {
			continue
		}
		img := s.cardArtImg(card, animation.id.String(), dl.previewView)
		if img == nil {
			continue
		}
		bounds := frame.bounds
		opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
		opts.GeoM.Scale(bounds.width/float64(img.Bounds().Dx()), bounds.height/float64(img.Bounds().Dy()))
		opts.GeoM.Translate(math.Round(bounds.x), math.Round(bounds.y))
		screen.DrawImage(img, opts)
	}
}

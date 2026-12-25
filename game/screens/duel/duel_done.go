package duel

import (
	"fmt"
	"image"
	"image/color"
	"uuid"

	"github.com/benprew/mage-go/pkg/mage/interactive"
	"github.com/benprew/s30/game/ui"
	"github.com/benprew/s30/game/ui/elements"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

func (s *DuelScreen) doneButtonActive() bool {
	if s.targetingCardID != uuid.Nil() {
		return s.targetSelectionComplete() || len(s.selectedTargetIDs) == 0
	}
	return s.humanHasPriority()
}

func (s *DuelScreen) doneButtonLabels() (string, string) {
	if s.targetingCardID != uuid.Nil() {
		count := len(s.selectedTargetIDs)
		noun := "targets"
		if count == 1 {
			noun = "target"
		}
		switch {
		case count == 0 && !s.targetSelectionComplete():
			return "Cancel", "Targeting"
		case len(s.targetingAction.MaxXByTargetCount) > 0:
			return "Choose X", fmt.Sprintf("%d %s", count, noun)
		case s.targetSelectionComplete():
			return "Confirm", fmt.Sprintf("%d %s", count, noun)
		default:
			return "Done", fmt.Sprintf("%d selected", count)
		}
	}

	if s.lastMsg == nil || s.lastMsg.State == nil {
		return "Done", ""
	}
	if !s.humanHasPriority() {
		return "Done", "Waiting..."
	}

	switch s.lastMsg.Prompt {
	case interactive.PromptAssignCombatDamage, interactive.PromptAssignDamage:
		return "Assign", "Confirm Damage"
	case interactive.PromptDeclareAttackers:
		if len(s.pendingAttackers) > 0 {
			return fmt.Sprintf("Attack (%d)", len(s.pendingAttackers)), "Declare Attackers"
		}
		return "No Attacks", "Skip Combat"
	case interactive.PromptDeclareBlockers:
		if len(s.pendingBlockers) > 0 {
			return fmt.Sprintf("Block (%d)", len(s.pendingBlockers)), "Confirm Blockers"
		}
		return "No Blocks", "Take Damage"
	}

	if len(s.lastMsg.State.StackItems) > 0 {
		return "Resolve", "Pass Priority"
	}

	if s.lastMsg.State.ActivePlayer != "You" {
		return "Pass", "Continue"
	}

	switch s.lastMsg.State.Step {
	case stepPrecombatMain:
		return "Next", "To Combat"
	case "Postcombat Main":
		return "End Turn", "Pass"
	case stepBeginCombat:
		return "Next", "To Attackers"
	case stepDeclareAttackers:
		return "Next", "To Blockers"
	case stepDeclareBlockers:
		return "Next", "To Damage"
	case stepEndOfCombat:
		return "Next", "Main Phase 2"
	default:
		return "Done", "Next Step"
	}
}

func (s *DuelScreen) drawDoneButton(screen *ebiten.Image) {
	rect := s.currentLayout().doneRect
	if rect.Empty() {
		return
	}

	active := s.doneButtonActive()
	hovered := active && ui.Position().In(rect)
	pressed := hovered && ui.Pressed()

	fill := color.RGBA{50, 48, 58, 235}
	topBevel := color.RGBA{76, 74, 88, 255}
	bottomBevel := color.RGBA{30, 28, 36, 255}
	border := color.RGBA{112, 108, 124, 255}
	primaryColor := color.RGBA{185, 182, 194, 255}
	secondaryColor := color.RGBA{145, 142, 156, 255}

	if active {
		fill = color.RGBA{196, 102, 22, 255}
		topBevel = color.RGBA{242, 166, 78, 255}
		bottomBevel = color.RGBA{128, 58, 10, 255}
		border = color.RGBA{255, 220, 120, 255}
		primaryColor = color.RGBA{255, 252, 240, 255}
		secondaryColor = color.RGBA{255, 232, 190, 255}
		if hovered {
			fill = color.RGBA{220, 120, 32, 255}
			border = color.RGBA{255, 240, 165, 255}
		}
		if pressed {
			fill = color.RGBA{164, 80, 14, 255}
			topBevel, bottomBevel = bottomBevel, topBevel
		}
	}

	x, y := float32(rect.Min.X), float32(rect.Min.Y)
	w, h := float32(rect.Dx()), float32(rect.Dy())

	vector.FillRect(screen, x-1, y-1, w+2, h+2, color.RGBA{20, 14, 10, 220}, false)
	vector.FillRect(screen, x, y, w, h, fill, false)
	vector.FillRect(screen, x+2, y+2, w-4, 3, topBevel, false)
	vector.FillRect(screen, x+2, y+h-5, w-4, 3, bottomBevel, false)
	vector.StrokeRect(screen, x, y, w, h, 2, border, false)

	primary, secondary := s.doneButtonLabels()
	offsetY := 0
	if pressed {
		offsetY = 1
	}
	padX := 8
	if secondary == "" {
		drawCenteredScaledText(screen, primary, 22, primaryColor,
			image.Rect(rect.Min.X+padX, rect.Min.Y+offsetY, rect.Max.X-padX, rect.Max.Y+offsetY))
		return
	}

	drawCenteredScaledText(screen, primary, 21, primaryColor,
		image.Rect(rect.Min.X+padX, rect.Min.Y+6+offsetY, rect.Max.X-padX, rect.Min.Y+38+offsetY))
	drawCenteredScaledText(screen, secondary, 13, secondaryColor,
		image.Rect(rect.Min.X+padX, rect.Min.Y+38+offsetY, rect.Max.X-padX, rect.Max.Y-6+offsetY))
}

func drawCenteredScaledText(screen *ebiten.Image, label string, size float64, col color.RGBA, bounds image.Rectangle) {
	if label == "" || bounds.Dx() <= 0 || bounds.Dy() <= 0 {
		return
	}
	txt := elements.NewText(size, label, bounds.Min.X, bounds.Min.Y)
	if width, _ := txt.Measure(); width > float64(bounds.Dx()) {
		txt = elements.NewText(size*float64(bounds.Dx())/width, label, bounds.Min.X, bounds.Min.Y)
	}
	txt.Color = col
	txt.HAlign, txt.VAlign = elements.AlignCenter, elements.AlignMiddle
	txt.BoundsW, txt.BoundsH = float64(bounds.Dx()), float64(bounds.Dy())
	txt.Draw(screen, nil, 1)
}

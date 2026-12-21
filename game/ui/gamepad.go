package ui

import (
	"math"

	"github.com/benprew/s30/game/timing"
	"github.com/hajimehoshi/ebiten/v2"
)

const (
	defaultPointerWidth  = 1024
	defaultPointerHeight = 768

	cursorMaxSpeedPerTick = 540.0 / timing.UpdatesPerSecond
	dpadMinSpeedScale     = 0.45
	dpadRampTicks         = timing.UpdatesPerSecond / 3

	stickDeadzone     = 0.20
	scrollDeadzone    = 0.25
	scrollRepeatTicks = timing.UpdatesPerSecond / 8
)

type gamepadState struct {
	moveX         float64
	moveY         float64
	scrollY       float64
	primaryDown   bool
	secondaryDown bool
	dpadActive    bool
}

func (g gamepadState) anyInput() bool {
	return g.moveX != 0 || g.moveY != 0 || g.scrollY != 0 || g.primaryDown || g.secondaryDown
}

func sampleGamepad() gamepadState {
	ids := ebiten.AppendGamepadIDs(nil)
	if len(ids) == 0 {
		return gamepadState{}
	}

	var stickX, stickY float64
	var dpadLeft, dpadRight, dpadUp, dpadDown bool
	var scrollY float64
	var primaryDown, secondaryDown bool

	for _, id := range ids {
		if ebiten.IsStandardGamepadLayoutAvailable(id) {
			dpadLeft = dpadLeft || ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonLeftLeft)
			dpadRight = dpadRight || ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonLeftRight)
			dpadUp = dpadUp || ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonLeftTop)
			dpadDown = dpadDown || ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonLeftBottom)

			sx, sy := applyRadialDeadzone(
				ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickHorizontal),
				ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisLeftStickVertical),
				stickDeadzone,
			)
			stickX += sx
			stickY += sy

			ry := ebiten.StandardGamepadAxisValue(id, ebiten.StandardGamepadAxisRightStickVertical)
			if math.Abs(ry) >= scrollDeadzone {
				scrollY += ry
			}

			primaryDown = primaryDown ||
				ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonRightBottom) ||
				ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonFrontBottomRight)
			secondaryDown = secondaryDown ||
				ebiten.IsStandardGamepadButtonPressed(id, ebiten.StandardGamepadButtonRightRight)
			continue
		}

		// Fallback for controllers without a standard layout mapping.
		axisCount := ebiten.GamepadAxisCount(id)
		if axisCount >= 2 {
			sx, sy := applyRadialDeadzone(
				ebiten.GamepadAxisValue(id, 0),
				ebiten.GamepadAxisValue(id, 1),
				stickDeadzone,
			)
			stickX += sx
			stickY += sy
		}
		if axisCount >= 4 {
			ry := ebiten.GamepadAxisValue(id, 3)
			if math.Abs(ry) >= scrollDeadzone {
				scrollY += ry
			}
		}
		buttonCount := ebiten.GamepadButtonCount(id)
		if buttonCount >= 1 {
			primaryDown = primaryDown || ebiten.IsGamepadButtonPressed(id, ebiten.GamepadButton(0))
		}
		if buttonCount >= 2 {
			secondaryDown = secondaryDown || ebiten.IsGamepadButtonPressed(id, ebiten.GamepadButton(1))
		}
	}

	dpadX, dpadY := dpadVector(dpadLeft, dpadRight, dpadUp, dpadDown)
	moveX, moveY := combineMoveVectors(stickX, stickY, dpadX, dpadY)

	return gamepadState{
		moveX:         moveX,
		moveY:         moveY,
		scrollY:       scrollY,
		primaryDown:   primaryDown,
		secondaryDown: secondaryDown,
		dpadActive:    dpadX != 0 || dpadY != 0,
	}
}

func applyRadialDeadzone(x, y, deadzone float64) (float64, float64) {
	mag := math.Hypot(x, y)
	if mag <= deadzone || mag == 0 {
		return 0, 0
	}
	scaled := math.Min((mag-deadzone)/(1.0-deadzone), 1.0)
	// Quadratic response curve improves precision for small stick movements.
	curved := scaled * scaled
	return (x / mag) * curved, (y / mag) * curved
}

func dpadVector(left, right, up, down bool) (float64, float64) {
	var x, y float64
	if left {
		x -= 1
	}
	if right {
		x += 1
	}
	if up {
		y -= 1
	}
	if down {
		y += 1
	}
	if x != 0 && y != 0 {
		inv := 1.0 / math.Sqrt2
		x *= inv
		y *= inv
	}
	return x, y
}

func combineMoveVectors(stickX, stickY, dpadX, dpadY float64) (float64, float64) {
	x := stickX + dpadX
	y := stickY + dpadY
	mag := math.Hypot(x, y)
	if mag > 1.0 {
		return x / mag, y / mag
	}
	return x, y
}

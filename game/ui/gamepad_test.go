package ui

import (
	"image"
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func newTestPointer() (*pointerManager, *[]ebiten.CursorModeType) {
	p := newPointer()
	var modes []ebiten.CursorModeType
	p.setCursorMode = func(mode ebiten.CursorModeType) {
		modes = append(modes, mode)
	}
	return p, &modes
}

func TestApplyRadialDeadzone(t *testing.T) {
	if x, y := applyRadialDeadzone(0.1, 0.1, stickDeadzone); x != 0 || y != 0 {
		t.Fatalf("inside deadzone = (%v, %v); want (0, 0)", x, y)
	}

	x, y := applyRadialDeadzone(1.0, 0, stickDeadzone)
	if math.Abs(x-1.0) > 1e-6 || y != 0 {
		t.Fatalf("full right = (%v, %v); want (1, 0)", x, y)
	}

	hx, hy := applyRadialDeadzone(0.6, 0, stickDeadzone)
	if hx <= 0 || hx >= 0.5 || hy != 0 {
		t.Fatalf("half deflection = (%v, %v); want (0 < x < 0.5, 0)", hx, hy)
	}
}

func TestDpadVectorNormalization(t *testing.T) {
	x, y := dpadVector(false, true, false, true)
	want := 1.0 / math.Sqrt2
	if math.Abs(x-want) > 1e-6 || math.Abs(y-want) > 1e-6 {
		t.Fatalf("diagonal dpad = (%v, %v); want (%v, %v)", x, y, want, want)
	}

	if ox, oy := dpadVector(true, true, false, false); ox != 0 || oy != 0 {
		t.Fatalf("opposite directions = (%v, %v); want (0, 0)", ox, oy)
	}
}

func TestGamepadMovesVirtualCursorAndSwitchesModes(t *testing.T) {
	p, modes := newTestPointer()
	p.setBounds(image.Rect(0, 0, 200, 100))

	// Initial mouse sample establishes mouse position.
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 40), false, false, 0, 0, gamepadState{}))
	if p.gamepadActive {
		t.Fatal("gamepadActive = true before any gamepad input")
	}

	// Move right with d-pad.
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 40), false, false, 0, 0, gamepadState{
		moveX:      1,
		dpadActive: true,
	}))
	if !p.gamepadActive {
		t.Fatal("gamepadActive = false after d-pad input")
	}
	if p.position.X <= 50 || p.position.Y != 40 {
		t.Fatalf("position after d-pad right = %v; want X > 50, Y == 40", p.position)
	}
	if len(*modes) != 1 || (*modes)[0] != ebiten.CursorModeHidden {
		t.Fatalf("cursor modes = %v; want [CursorModeHidden]", *modes)
	}

	// Staying idle keeps virtual cursor active at its moved position.
	movedPos := p.position
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 40), false, false, 0, 0, gamepadState{}))
	if !p.gamepadActive || p.position != movedPos {
		t.Fatalf("idle gamepad tick = active:%t pos:%v; want active:true pos:%v", p.gamepadActive, p.position, movedPos)
	}

	// Moving the physical mouse exits gamepad mode and restores cursor visibility.
	p.advance(p.samplePointerOrGamepad(image.Pt(60, 40), false, false, 0, 0, gamepadState{}))
	if p.gamepadActive {
		t.Fatal("gamepadActive = true after physical mouse movement")
	}
	if p.position != image.Pt(60, 40) {
		t.Fatalf("position after mouse movement = %v; want (60, 40)", p.position)
	}
	if len(*modes) != 2 || (*modes)[1] != ebiten.CursorModeVisible {
		t.Fatalf("cursor modes = %v; want [CursorModeHidden CursorModeVisible]", *modes)
	}
}

func TestGamepadStartsAtCenterWhenMouseOutsideBounds(t *testing.T) {
	p, _ := newTestPointer()
	p.setBounds(image.Rect(0, 0, 200, 100))

	p.advance(p.samplePointerOrGamepad(image.Pt(0, 0), false, false, 0, 0, gamepadState{
		primaryDown: true,
	}))
	if !p.gamepadActive {
		t.Fatal("gamepadActive = false")
	}
	if p.position != image.Pt(100, 50) {
		t.Fatalf("position = %v; want (100, 50)", p.position)
	}
}

func TestGamepadCursorClampsToBounds(t *testing.T) {
	p, _ := newTestPointer()
	p.setBounds(image.Rect(0, 0, 100, 80))
	p.advance(p.samplePointerOrGamepad(image.Pt(95, 75), false, false, 0, 0, gamepadState{}))

	for range 20 {
		p.advance(p.samplePointerOrGamepad(image.Pt(95, 75), false, false, 0, 0, gamepadState{
			moveX: 1,
			moveY: 1,
		}))
	}
	if p.position != image.Pt(99, 79) {
		t.Fatalf("clamped max position = %v; want (99, 79)", p.position)
	}

	for range 40 {
		p.advance(p.samplePointerOrGamepad(image.Pt(95, 75), false, false, 0, 0, gamepadState{
			moveX: -1,
			moveY: -1,
		}))
	}
	if p.position != image.Pt(0, 0) {
		t.Fatalf("clamped min position = %v; want (0, 0)", p.position)
	}
}

func TestGamepadClickDragAndSecondaryClick(t *testing.T) {
	p, _ := newTestPointer()
	p.setBounds(image.Rect(0, 0, 200, 200))
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 50), false, false, 0, 0, gamepadState{}))

	// Primary press and release produces JustPressed and Click.
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 50), false, false, 0, 0, gamepadState{primaryDown: true}))
	if !p.JustPressed() || !p.Pressed() {
		t.Fatal("expected JustPressed and Pressed on gamepad primary down")
	}
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 50), false, false, 0, 0, gamepadState{}))
	if !p.Click(image.Rect(40, 40, 60, 60)) {
		t.Fatal("expected Click on gamepad primary release")
	}

	// Secondary button fires once on press edge.
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 50), false, false, 0, 0, gamepadState{secondaryDown: true}))
	if !p.SecondaryClick() {
		t.Fatal("expected SecondaryClick on initial press")
	}
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 50), false, false, 0, 0, gamepadState{secondaryDown: true}))
	if p.SecondaryClick() {
		t.Fatal("SecondaryClick must not repeat while held")
	}

	// Holding primary while moving triggers drag.
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 50), false, false, 0, 0, gamepadState{primaryDown: true}))
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 50), false, false, 0, 0, gamepadState{
		moveX:       1,
		primaryDown: true,
	}))
	if _, started := p.DragStart(); !started {
		t.Fatal("expected DragStart when moving with primary held")
	}
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 50), false, false, 0, 0, gamepadState{}))
	if _, ended := p.DragEnd(); !ended {
		t.Fatal("expected DragEnd on release")
	}
}

func TestGamepadRightStickScrollThrottling(t *testing.T) {
	p, _ := newTestPointer()
	p.setBounds(image.Rect(0, 0, 200, 200))
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 50), false, false, 0, 0, gamepadState{}))

	// Pushing right stick up (negative Y) emits positive wheelY immediately.
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 50), false, false, 0, 0, gamepadState{scrollY: -1}))
	_, wy := p.Wheel()
	if wy != 1 {
		t.Fatalf("initial wheelY = %v; want 1", wy)
	}

	// Immediate next tick is throttled to 0.
	p.advance(p.samplePointerOrGamepad(image.Pt(50, 50), false, false, 0, 0, gamepadState{scrollY: -1}))
	_, wy = p.Wheel()
	if wy != 0 {
		t.Fatalf("throttled wheelY = %v; want 0", wy)
	}

	// After cooldown ticks, it repeats.
	for range scrollRepeatTicks {
		p.advance(p.samplePointerOrGamepad(image.Pt(50, 50), false, false, 0, 0, gamepadState{scrollY: -1}))
	}
	_, wy = p.Wheel()
	if wy != 1 {
		t.Fatalf("repeated wheelY = %v; want 1", wy)
	}
}

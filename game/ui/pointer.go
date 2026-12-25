package ui

import (
	"image"
	"math"

	"github.com/benprew/s30/game/timing"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

const (
	dragDistance      = 8
	touchDragDistance = 24
	longPressTicks    = timing.UpdatesPerSecond / 2
)

// Drag describes the movement of a click-and-drag gesture.
type Drag struct {
	Start    image.Point
	Position image.Point
	Delta    image.Point
}

type pointerSample struct {
	position      image.Point
	down          bool
	secondaryDown bool
	wheelX        float64
	wheelY        float64
	touch         bool
}

// pointerManager provides high-level click and drag gestures for mouse, touch,
// and gamepad input.
type pointerManager struct {
	position             image.Point
	previous             image.Point
	dragStart            image.Point
	down                 bool
	justPressed          bool
	secondaryDown        bool
	secondaryClicked     bool
	wheelX               float64
	wheelY               float64
	dragging             bool
	clicked              bool
	dragStarted          bool
	dragEnded            bool
	longPressed          bool
	holdTicks            int
	consumed             bool
	touch                bool
	activeTouch          ebiten.TouchID
	hasTouch             bool
	bounds               image.Rectangle
	gamepadActive        bool
	cursorX              float64
	cursorY              float64
	dpadHoldTicks        int
	scrollRepeatCooldown int
	lastMousePos         image.Point
	hasMousePos          bool
	setCursorMode        func(ebiten.CursorModeType)
}

var pointer = newPointer()

func newPointer() *pointerManager {
	return &pointerManager{
		bounds:        image.Rect(0, 0, defaultPointerWidth, defaultPointerHeight),
		setCursorMode: ebiten.SetCursorMode,
	}
}

// SetPointerBounds sets the screen bounds used to clamp the virtual gamepad cursor.
func SetPointerBounds(bounds image.Rectangle) {
	pointer.setBounds(bounds)
}

// UpdatePointer samples the primary pointer. It must be called once at the
// start of each game tick before querying gestures.
func UpdatePointer() {
	pointer.update()
}

// Position returns the pointer's current position.
func Position() image.Point {
	return pointer.position
}

// TouchInput returns true for a touch sample or its release.
func TouchInput() bool {
	return pointer.touch
}

// GamepadCursorActive reports whether the virtual gamepad cursor is currently active.
func GamepadCursorActive() bool {
	return pointer.gamepadActive
}

// Pressed reports whether the primary pointer is currently held down.
func Pressed() bool {
	return pointer.Pressed()
}

// JustPressed reports whether the primary pointer became pressed this tick.
func JustPressed() bool {
	return pointer.JustPressed()
}

// SecondaryClick reports whether the secondary button (right click or gamepad B)
// was pressed this tick.
func SecondaryClick() bool {
	return pointer.SecondaryClick()
}

// Wheel returns the scroll wheel delta for the current tick from mouse or gamepad.
func Wheel() (float64, float64) {
	return pointer.Wheel()
}

// LongPress reports whether a stationary press in bounds reached the hold
// threshold this tick.
func LongPress(bounds image.Rectangle) bool {
	return pointer.LongPress(bounds)
}

// Click reports whether a click started and ended within bounds this tick.
func Click(bounds image.Rectangle) bool {
	return pointer.click(bounds)
}

// DragStart returns the drag that crossed the movement threshold this tick.
func DragStart() (Drag, bool) {
	return pointer.drag(), pointer.dragStarted
}

// Dragging returns the active drag, if any.
func Dragging() (Drag, bool) {
	return pointer.drag(), pointer.dragging
}

// DragEnd returns the drag completed during this tick.
func DragEnd() (Drag, bool) {
	return pointer.drag(), pointer.dragEnded
}

func (p *pointerManager) setBounds(bounds image.Rectangle) {
	if bounds.Empty() {
		return
	}
	p.bounds = bounds
	if p.gamepadActive {
		p.clampCursor()
	}
}

func (p *pointerManager) update() {
	p.advance(p.sample())
}

func (p *pointerManager) Click(bounds image.Rectangle) bool {
	return p.click(bounds)
}

func (p *pointerManager) Pressed() bool {
	return p.down
}

func (p *pointerManager) JustPressed() bool {
	return p.justPressed
}

func (p *pointerManager) SecondaryClick() bool {
	return p.secondaryClicked
}

func (p *pointerManager) Wheel() (float64, float64) {
	return p.wheelX, p.wheelY
}

func (p *pointerManager) LongPress(bounds image.Rectangle) bool {
	return p.longPressed && p.dragStart.In(bounds) && p.position.In(bounds)
}

// DragStart returns the drag that crossed the movement threshold this tick.
func (p *pointerManager) DragStart() (Drag, bool) {
	return p.drag(), p.dragStarted
}

// Dragging returns the active drag, if any.
func (p *pointerManager) Dragging() (Drag, bool) {
	return p.drag(), p.dragging
}

// DragEnd returns the drag completed during this tick.
func (p *pointerManager) DragEnd() (Drag, bool) {
	return p.drag(), p.dragEnded
}

func (p *pointerManager) advance(sample pointerSample) {
	p.clicked = false
	p.justPressed = false
	p.secondaryClicked = sample.secondaryDown && !p.secondaryDown
	p.secondaryDown = sample.secondaryDown
	p.wheelX = sample.wheelX
	p.wheelY = sample.wheelY
	p.dragStarted = false
	p.dragEnded = false
	p.longPressed = false
	p.previous = p.position
	p.position = sample.position
	p.touch = sample.touch

	pressed := sample.down && !p.down
	released := !sample.down && p.down
	p.justPressed = pressed
	if pressed {
		p.previous = sample.position
		p.dragStart = sample.position
		p.holdTicks = 1
		p.consumed = false
	}
	if sample.down && !pressed {
		p.holdTicks++
	}

	threshold := dragThreshold(sample.touch)
	if sample.down && !p.dragging && distanceSquared(sample.position, p.dragStart) >= threshold*threshold {
		p.dragging = true
		p.dragStarted = true
	}
	if sample.down && !p.dragging && !p.consumed && p.holdTicks >= longPressTicks {
		p.longPressed = true
		p.consumed = true
	}

	if released {
		if p.dragging {
			p.dragEnded = true
			p.dragging = false
		} else if !p.consumed {
			p.clicked = true
		}
		p.holdTicks = 0
	}
	p.down = sample.down
}

func (p *pointerManager) drag() Drag {
	return Drag{
		Start:    p.dragStart,
		Position: p.position,
		Delta:    p.position.Sub(p.previous),
	}
}

func (p *pointerManager) click(bounds image.Rectangle) bool {
	return p.clicked && p.dragStart.In(bounds) && p.position.In(bounds)
}

func (p *pointerManager) setGamepadActive(active bool) {
	if p.gamepadActive == active {
		return
	}
	p.gamepadActive = active
	if p.setCursorMode == nil {
		return
	}
	if active {
		p.setCursorMode(ebiten.CursorModeHidden)
	} else {
		p.setCursorMode(ebiten.CursorModeVisible)
	}
}

func (p *pointerManager) clampCursor() {
	if p.bounds.Empty() {
		return
	}
	minX := float64(p.bounds.Min.X)
	minY := float64(p.bounds.Min.Y)
	maxX := float64(p.bounds.Max.X - 1)
	maxY := float64(p.bounds.Max.Y - 1)
	p.cursorX = math.Max(minX, math.Min(maxX, p.cursorX))
	p.cursorY = math.Max(minY, math.Min(maxY, p.cursorY))
}

func (p *pointerManager) sample() pointerSample {
	if p.hasTouch {
		for _, id := range ebiten.AppendTouchIDs(nil) {
			if id == p.activeTouch {
				x, y := ebiten.TouchPosition(id)
				p.setGamepadActive(false)
				return pointerSample{position: image.Pt(x, y), down: true, touch: true}
			}
		}
		for _, id := range inpututil.AppendJustReleasedTouchIDs(nil) {
			if id == p.activeTouch {
				x, y := inpututil.TouchPositionInPreviousTick(id)
				p.hasTouch = false
				p.setGamepadActive(false)
				return pointerSample{position: image.Pt(x, y), touch: true}
			}
		}
		p.hasTouch = false
		p.setGamepadActive(false)
		return pointerSample{position: p.position, touch: true}
	}

	if touches := ebiten.AppendTouchIDs(nil); len(touches) > 0 {
		p.activeTouch = touches[0]
		p.hasTouch = true
		x, y := ebiten.TouchPosition(p.activeTouch)
		p.setGamepadActive(false)
		return pointerSample{position: image.Pt(x, y), down: true, touch: true}
	}

	mx, my := ebiten.CursorPosition()
	wheelX, wheelY := ebiten.Wheel()
	return p.samplePointerOrGamepad(
		image.Pt(mx, my),
		ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft),
		ebiten.IsMouseButtonPressed(ebiten.MouseButtonRight),
		wheelX,
		wheelY,
		sampleGamepad(),
	)
}

func (p *pointerManager) samplePointerOrGamepad(
	mousePos image.Point,
	mouseDown bool,
	mouseRightDown bool,
	mouseWheelX float64,
	mouseWheelY float64,
	gp gamepadState,
) pointerSample {
	mouseMoved := p.hasMousePos && mousePos != p.lastMousePos
	mouseActive := mouseMoved || mouseDown || mouseRightDown || mouseWheelX != 0 || mouseWheelY != 0

	if mouseActive {
		p.lastMousePos = mousePos
		p.hasMousePos = true
		p.dpadHoldTicks = 0
		p.scrollRepeatCooldown = 0
		p.setGamepadActive(false)
		return pointerSample{
			position:      mousePos,
			down:          mouseDown,
			secondaryDown: mouseRightDown,
			wheelX:        mouseWheelX,
			wheelY:        mouseWheelY,
		}
	}

	if gp.anyInput() || p.gamepadActive {
		if !p.gamepadActive {
			start := mousePos
			if !start.In(p.bounds) || start == (image.Point{}) {
				start = image.Pt(
					p.bounds.Min.X+p.bounds.Dx()/2,
					p.bounds.Min.Y+p.bounds.Dy()/2,
				)
			}
			p.cursorX = float64(start.X)
			p.cursorY = float64(start.Y)
			p.lastMousePos = mousePos
			p.hasMousePos = true
			p.setGamepadActive(true)
		}

		speed := cursorMaxSpeedPerTick
		if gp.dpadActive {
			p.dpadHoldTicks++
			ramp := math.Min(float64(p.dpadHoldTicks-1)/float64(dpadRampTicks), 1.0)
			speed *= dpadMinSpeedScale + (1.0-dpadMinSpeedScale)*ramp
		} else {
			p.dpadHoldTicks = 0
		}

		p.cursorX += gp.moveX * speed
		p.cursorY += gp.moveY * speed
		p.clampCursor()

		var gpWheelY float64
		if gp.scrollY != 0 {
			if p.scrollRepeatCooldown <= 0 {
				if gp.scrollY < 0 {
					gpWheelY = 1
				} else {
					gpWheelY = -1
				}
				p.scrollRepeatCooldown = scrollRepeatTicks
			} else {
				p.scrollRepeatCooldown--
			}
		} else {
			p.scrollRepeatCooldown = 0
		}

		return pointerSample{
			position:      image.Pt(int(math.Round(p.cursorX)), int(math.Round(p.cursorY))),
			down:          gp.primaryDown,
			secondaryDown: gp.secondaryDown,
			wheelY:        gpWheelY,
		}
	}

	p.lastMousePos = mousePos
	p.hasMousePos = true
	return pointerSample{
		position:      mousePos,
		down:          mouseDown,
		secondaryDown: mouseRightDown,
		wheelX:        mouseWheelX,
		wheelY:        mouseWheelY,
	}
}

func dragThreshold(touch bool) int {
	if touch {
		return touchDragDistance
	}
	return dragDistance
}

func distanceSquared(a, b image.Point) int {
	delta := a.Sub(b)
	return delta.X*delta.X + delta.Y*delta.Y
}

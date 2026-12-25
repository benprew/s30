package elements

import (
	"fmt"
	"math"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/ui/imageutil"
	"github.com/benprew/s30/game/ui/layout"
	"github.com/hajimehoshi/ebiten/v2"
)

// Orientation constants for ScrollableList
const (
	OrientationHorizontal = 0
	OrientationVertical   = 1
)

// horizontalEdgeMargin is the gap between the carousel edge and the first/last
// card. In horizontal orientation the nav buttons sit in the bottom corners, so
// cards don't need horizontal space reserved for them.
const horizontalEdgeMargin = 12

// horizontalTopMargin is the vertical gap between the carousel top and the cards
// in horizontal orientation.
const horizontalTopMargin = 10

// ScrollableList displays a page of buttons with single-item and page navigation.
type ScrollableList struct {
	items               []*Button
	backgroundTransform ebiten.GeoM
	background          *ebiten.Image
	width               int
	height              int
	orientation         int
	itemPadding         int
	currentOffset       int // Index of the first visible item
	visibleCount        int // Number of items that fit in the viewport

	// Navigation buttons
	fwdBackBtn *Button // Forward backward (one item back)
	ffBackBtn  *Button // Fast-forward backward (one page back)
	fwdBtn     *Button // Forward (one item forward)
	ffBtn      *Button // Fast-forward (one page forward)

	Position *layout.Position
}

// NewScrollableList creates a horizontal or vertical list at the given anchor.
func NewScrollableList(
	items []*Button,
	background *ebiten.Image,
	width int,
	height int,
	orientation int,
	position *layout.Position,
) (*ScrollableList, error) {
	sprites, err := imageutil.LoadAssetMappedSprite(assets.PathMiniMapFrameSprite, assets.PathMiniMapFrameSpriteMap)
	if err != nil {
		return nil, fmt.Errorf("failed to load map button sprites: %w", err)
	}

	navButton := func(prefix string, angle float64) *Button {
		sprite := func(state string) *ebiten.Image {
			img := sprites[prefix+"_"+state]
			if orientation == OrientationVertical {
				return img
			}
			size := img.Bounds().Size()
			rotated := ebiten.NewImage(size.Y, size.X)
			op := &ebiten.DrawImageOptions{}
			op.GeoM.Translate(-float64(size.X)/2, -float64(size.Y)/2)
			op.GeoM.Rotate(angle)
			op.GeoM.Translate(float64(size.Y)/2, float64(size.X)/2)
			rotated.DrawImage(img, op)
			return rotated
		}
		return NewButton(sprite("norm"), sprite("hover"), sprite("press"), 0, 0, 1)
	}

	sl := &ScrollableList{
		items:       items,
		background:  background,
		height:      height,
		orientation: orientation,
		itemPadding: 15,
		Position:    position,
		ffBackBtn:   navButton("ff", math.Pi/2),
		fwdBackBtn:  navButton("fwd", math.Pi/2),
		fwdBtn:      navButton("fwd", -math.Pi/2),
		ffBtn:       navButton("ff", -math.Pi/2),
	}
	sl.SetWidth(width)
	return sl, nil
}

// SetWidth reflows the controls without recreating the buttons or the background.
func (sl *ScrollableList) SetWidth(width int) {
	sl.width = width
	if sl.background != nil {
		size := sl.background.Bounds().Size()
		sl.backgroundTransform.Reset()
		sl.backgroundTransform.Scale(float64(width)/float64(size.X), float64(sl.height)/float64(size.Y))
	}
	at := func(x, y int) *layout.Position {
		pos := *sl.Position
		pos.OffsetX += x
		pos.OffsetY += y
		return &pos
	}
	bottom := sl.height - sl.fwdBtn.Bounds.Dy()
	backY, forwardX := 0, 0
	if sl.orientation == OrientationHorizontal {
		backY = bottom
		forwardX = width - sl.fwdBtn.Bounds.Dx() - sl.ffBtn.Bounds.Dx()
	}
	sl.ffBackBtn.Position = at(0, backY)
	sl.fwdBackBtn.Position = at(sl.ffBackBtn.Bounds.Dx(), backY)
	sl.fwdBtn.Position = at(forwardX, bottom)
	sl.ffBtn.Position = at(forwardX+sl.fwdBtn.Bounds.Dx(), bottom)
	sl.visibleCount = sl.calculateVisibleCount()
	sl.currentOffset = min(sl.currentOffset, max(0, len(sl.items)-sl.visibleCount))
}

// calculateVisibleCount determines how many items fit in the viewport
func (sl *ScrollableList) calculateVisibleCount() int {
	if len(sl.items) == 0 {
		return 0
	}

	// Get the size of a single item
	firstItem := sl.items[0]
	itemBounds := firstItem.Bounds

	if sl.orientation == OrientationVertical {
		// Calculate based on height
		itemHeight := itemBounds.Dy() + sl.itemPadding
		// Reserve space for navigation buttons
		btnHeight := sl.fwdBtn.Bounds.Dy()
		availableHeight := sl.height - (2 * btnHeight)
		return availableHeight / itemHeight
	} else {
		// Calculate based on width. Nav buttons live in the bottom corners,
		// so only the edge margins reduce the usable width.
		itemWidth := itemBounds.Dx() + sl.itemPadding
		availableWidth := sl.width - (2 * horizontalEdgeMargin)
		return availableWidth / itemWidth
	}
}

// scrollForward moves the list forward by one item
func (sl *ScrollableList) scrollForward() {
	if sl.currentOffset+sl.visibleCount < len(sl.items) {
		sl.currentOffset++
	}
}

// scrollFastForward moves the list forward by one page
func (sl *ScrollableList) scrollFastForward() {
	newOffset := sl.currentOffset + sl.visibleCount
	if newOffset >= len(sl.items) {
		// Go to the last page
		sl.currentOffset = max(len(sl.items)-sl.visibleCount, 0)
	} else {
		sl.currentOffset = newOffset
	}
}

// scrollBackward moves the list backward by one item
func (sl *ScrollableList) scrollBackward() {
	if sl.currentOffset > 0 {
		sl.currentOffset--
	}
}

// scrollFastBackward moves the list backward by one page
func (sl *ScrollableList) scrollFastBackward() {
	newOffset := sl.currentOffset - sl.visibleCount
	sl.currentOffset = max(newOffset, 0)
}

// Update handles button clicks and scrolling
func (sl *ScrollableList) Update(opts *ebiten.DrawImageOptions, scale float64, screenW, screenH int) {
	// Resolve list position
	offsetX, offsetY := sl.Position.Resolve(int(float64(screenW)/scale), int(float64(screenH)/scale))

	// Update navigation buttons state
	sl.fwdBtn.Update(opts, scale, screenW, screenH)
	sl.ffBtn.Update(opts, scale, screenW, screenH)
	sl.fwdBackBtn.Update(opts, scale, screenW, screenH)
	sl.ffBackBtn.Update(opts, scale, screenW, screenH)

	// Check for navigation button clicks
	if sl.fwdBtn.IsClicked() {
		sl.scrollForward()
		sl.fwdBtn.State = StateNormal
	}
	if sl.ffBtn.IsClicked() {
		sl.scrollFastForward()
		sl.ffBtn.State = StateNormal
	}
	if sl.fwdBackBtn.IsClicked() {
		sl.scrollBackward()
		sl.fwdBackBtn.State = StateNormal
	}
	if sl.ffBackBtn.IsClicked() {
		sl.scrollFastBackward()
		sl.ffBackBtn.State = StateNormal
	}

	// Update visible items positions
	endIdx := min(sl.currentOffset+sl.visibleCount, len(sl.items))

	if sl.orientation == OrientationVertical {
		// Vertical: Stack items starting after top buttons
		currentY := sl.ffBackBtn.Bounds.Dy()

		for i := sl.currentOffset; i < endIdx; i++ {
			sl.items[i].MoveTo(offsetX, offsetY+currentY)
			sl.items[i].Update(opts, scale, screenW, screenH)
			currentY += sl.items[i].Bounds.Dy() + sl.itemPadding
		}
	} else {
		// Horizontal: Stack items starting at the left edge margin
		currentX := horizontalEdgeMargin

		for i := sl.currentOffset; i < endIdx; i++ {
			sl.items[i].MoveTo(offsetX+currentX, offsetY+horizontalTopMargin)
			sl.items[i].Update(opts, scale, screenW, screenH)
			currentX += sl.items[i].Bounds.Dx() + sl.itemPadding
		}
	}
}

// Draw renders the list and visible items
func (sl *ScrollableList) Draw(screen *ebiten.Image, opts *ebiten.DrawImageOptions, scale float64) {
	// Draw background using the passed options (which likely include translation)
	if sl.background != nil {
		bg := *opts
		bg.GeoM = sl.backgroundTransform
		bg.GeoM.Concat(opts.GeoM)
		bg.Filter = ebiten.FilterLinear
		screen.DrawImage(sl.background, &bg)
	}

	// For buttons, they have been moved to absolute positions in Update().
	// So we should draw them with Identity options (no translation),
	// otherwise they will be double-translated.
	identityOpts := &ebiten.DrawImageOptions{}

	// Draw navigation buttons
	sl.ffBackBtn.Draw(screen, identityOpts, scale)
	sl.fwdBackBtn.Draw(screen, identityOpts, scale)
	sl.fwdBtn.Draw(screen, identityOpts, scale)
	sl.ffBtn.Draw(screen, identityOpts, scale)

	// Draw visible items
	endIdx := min(sl.currentOffset+sl.visibleCount, len(sl.items))

	for i := sl.currentOffset; i < endIdx; i++ {
		sl.items[i].Draw(screen, identityOpts, scale)
	}
}

// GetItems returns the list of buttons in the scrollable list
func (sl *ScrollableList) GetItems() []*Button {
	return sl.items
}

// SetItems sets the list of buttons and recalculates visible count
func (sl *ScrollableList) SetItems(items []*Button) {
	sl.items = items
	sl.visibleCount = sl.calculateVisibleCount()
	if sl.currentOffset >= len(items) {
		sl.currentOffset = 0
	}
}

// ResetScroll moves the list back to the first item.
func (sl *ScrollableList) ResetScroll() {
	sl.currentOffset = 0
}

// GetCurrentOffset returns the current scroll offset
func (sl *ScrollableList) GetCurrentOffset() int {
	return sl.currentOffset
}

// GetVisibleCount returns the number of visible items
func (sl *ScrollableList) GetVisibleCount() int {
	return sl.visibleCount
}

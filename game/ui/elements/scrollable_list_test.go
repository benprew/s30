package elements

import (
	"testing"

	"github.com/benprew/s30/game/ui/layout"
	"github.com/hajimehoshi/ebiten/v2"
)

func TestScrollableListWidthReflowsNavigation(t *testing.T) {
	img := ebiten.NewImage(147, 129)
	bg := ebiten.NewImage(512, 90)
	items := make([]*Button, 12)
	for i := range items {
		items[i] = NewButton(img, img, img, 0, 0, 1)
	}
	list, err := NewScrollableList(items, bg, 1024, 180, OrientationHorizontal, &layout.Position{OffsetY: 588})
	if err != nil {
		t.Fatal(err)
	}
	list.scrollFastForward()
	if list.GetCurrentOffset() != 6 {
		t.Fatal("expected second page")
	}
	for _, width := range []int{1366, 1707, 1024} {
		list.SetWidth(width)
		last := list.ffBtn.getPositionWithDims(width, 768, 1)
		prev := list.fwdBtn.getPositionWithDims(width, 768, 1)
		if last.Max.X != width || last.Max.Y != 768 || prev.Max.X != last.Min.X {
			t.Errorf("width %d: misplaced buttons %v, %v", width, prev, last)
		}
		x, y := list.backgroundTransform.Apply(512, 90)
		if list.background != bg || x != float64(width) || y != 180 {
			t.Errorf("width %d: background ends at %v, %v", width, x, y)
		}
		if list.GetCurrentOffset()+list.GetVisibleCount() > len(items) {
			t.Errorf("width %d: last page has empty slots", width)
		}
	}
}

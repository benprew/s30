package screenui

import "math"

const (
	BaseScreenW = 1024
	BaseScreenH = 768
	MaxScreenW  = 1720
)

// WidescreenScreen is implemented by screens that adapt to widths beyond 1024px.
type WidescreenScreen interface {
	SupportsWidescreen() bool
}

// LayoutWidth returns the virtual screen width for a fixed 768px height.
func LayoutWidth(outsideWidth, outsideHeight int) int {
	if outsideWidth <= 0 || outsideHeight <= 0 {
		return BaseScreenW
	}
	w := int(math.Round(float64(BaseScreenH) * float64(outsideWidth) / float64(outsideHeight)))
	return min(max(w, BaseScreenW), MaxScreenW)
}

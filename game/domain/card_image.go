package domain

import (
	"container/list"
	"fmt"
	"image"
	"weak"

	"github.com/hajimehoshi/ebiten/v2"
)

const cardImageVariantLimit = 1024

var cardViewSizes = [...]image.Point{
	CardViewFull:     {X: CardFullWidth, Y: CardFullHeight},
	CardViewArtOnly:  {X: CardArtWidth, Y: CardArtHeight},
	CardViewFullMini: {X: CardFullMiniWidth, Y: CardFullMiniHeight},
	CardViewArtMini:  {X: CardArtMiniWidth, Y: CardArtMiniHeight},
}

// A screen can keep a view after eviction. Keep a weak reference so that
// the cache can update the view without extending its lifetime.
type cardImageView struct {
	live    weak.Pointer[ebiten.Image]
	element *list.Element
}

type retainedView struct {
	slot  *cardImageView
	image *ebiten.Image
}

func (c *cardImageGeneration) retainVariant(slot *cardImageView, img *ebiten.Image) {
	if slot.element != nil {
		c.variants.MoveToFront(slot.element)
		return
	}
	slot.element = c.variants.PushFront(retainedView{slot, img})
	if c.variants.Len() > cardImageVariantLimit {
		oldest := c.variants.Remove(c.variants.Back()).(retainedView)
		oldest.slot.element = nil
	}
}

func (e *artworkEntry) hasViews() bool {
	for i := range e.views {
		if e.views[i].live.Value() != nil {
			return true
		}
	}
	return false
}

// CardImage returns a shared image. The cache updates its pixels when the artwork arrives.
func (card *Card) CardImage(view CardView) (*ebiten.Image, error) {
	return card.DefaultArtwork().CardImage(view)
}

func (c *cardImageGeneration) view(art Artwork, view CardView) (*ebiten.Image, error) {
	if view < 0 || int(view) >= len(cardViewSizes) {
		return nil, fmt.Errorf("unknown card view: %d", view)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.enqueueLocked(true, []Artwork{art})
	entry := c.entries[art.ID]
	slot := &entry.views[view]
	img := slot.live.Value()
	if img == nil {
		size := cardViewSizes[view]
		img = ebiten.NewImage(size.X, size.Y)
		slot.live = weak.Make(img)
		if entry.image != nil {
			drawCardView(img, entry.image, view)
		} else {
			c.drawPlaceholder(img, art.CardName, view)
		}
	}
	if entry.image != nil && view != CardViewFull {
		c.retainVariant(slot, img)
	}
	return img, nil
}

func drawCardView(dst, src *ebiten.Image, view CardView) {
	if view == CardViewArtOnly || view == CardViewArtMini {
		src = src.SubImage(image.Rect(0, 0, src.Bounds().Dx(), cardSourceArtHeight)).(*ebiten.Image)
	}
	opts := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendCopy}
	opts.GeoM.Scale(float64(dst.Bounds().Dx())/float64(src.Bounds().Dx()), float64(dst.Bounds().Dy())/float64(src.Bounds().Dy()))
	dst.DrawImage(src, opts)
}

func (c *cardImageGeneration) publish(entry *artworkEntry, img *image.RGBA) {
	full := entry.views[CardViewFull].live.Value()
	if full == nil {
		full = ebiten.NewImageFromImage(img)
		entry.views[CardViewFull].live = weak.Make(full)
	} else {
		full.WritePixels(img.Pix)
	}
	entry.image = full
	for view := CardView(1); int(view) < len(entry.views); view++ {
		slot := &entry.views[view]
		if dst := slot.live.Value(); dst != nil {
			drawCardView(dst, full, view)
			c.retainVariant(slot, dst)
		}
	}
}

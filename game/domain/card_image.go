package domain

import (
	"container/list"
	"fmt"
	"image"
	"weak"

	"github.com/hajimehoshi/ebiten/v2"
)

const cardImageLimit = 512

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
	ready   bool
}

type retainedView struct {
	slot  *cardImageView
	image *ebiten.Image
}

type imageLRU struct {
	list.List
	limit int
}

func (l *imageLRU) retain(slot *cardImageView, img *ebiten.Image) {
	if slot.element != nil {
		l.MoveToFront(slot.element)
		return
	}
	slot.element = l.PushFront(retainedView{slot, img})
	if l.Len() > l.limit {
		oldest := l.Remove(l.Back()).(retainedView)
		oldest.slot.element = nil
	}
}

func (c *cardImageGeneration) releasePlaceholders(entry *artworkEntry) {
	for i := range entry.views {
		slot := &entry.views[i]
		if !slot.ready && slot.element != nil {
			c.placeholders.Remove(slot.element)
			slot.element = nil
		}
	}
}

func (c *cardImageGeneration) retainArt(slot *cardImageView, img *ebiten.Image, view CardView) {
	slot.ready = true
	if view == CardViewFull {
		c.full.retain(slot, img)
	} else {
		c.variants.retain(slot, img)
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
	entry := c.entries[art.ID]
	if entry != nil {
		slot := &entry.views[view]
		if img := slot.live.Value(); img != nil && slot.ready {
			c.retainArt(slot, img, view)
			return img, nil
		}
	}
	c.enqueueLocked(true, []Artwork{art})
	entry = c.entries[art.ID]
	slot := &entry.views[view]
	img := slot.live.Value()
	if img == nil {
		size := cardViewSizes[view]
		img = ebiten.NewImage(size.X, size.Y)
		slot.live = weak.Make(img)
		if entry.state == artworkReady {
			full := entry.views[CardViewFull].element.Value.(retainedView).image
			drawCardView(img, full, view)
			c.retainArt(slot, img, view)
			return img, nil
		}
		slot.ready = false
		c.drawPlaceholder(img, art.CardName, view)
	}
	if entry.state != artworkFailed {
		c.placeholders.retain(slot, img)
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
	c.releasePlaceholders(entry)
	c.retainArt(&entry.views[CardViewFull], full, CardViewFull)
	for view := CardView(1); int(view) < len(entry.views); view++ {
		slot := &entry.views[view]
		if dst := slot.live.Value(); dst != nil {
			drawCardView(dst, full, view)
			c.retainArt(slot, dst, view)
		}
	}
}

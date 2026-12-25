package domain

import (
	"container/list"
	"fmt"
	"image"
	"weak"

	"github.com/hajimehoshi/ebiten/v2"
)

const (
	cardImageLimit    = 512
	largePreviewLimit = 16
)

var cardViewSizes = [...]image.Point{
	CardViewFull:     {X: CardFullWidth, Y: CardFullHeight},
	CardViewArtOnly:  {X: CardArtWidth, Y: CardArtHeight},
	CardViewFullMini: {X: CardFullMiniWidth, Y: CardFullMiniHeight},
	CardViewArtMini:  {X: CardArtMiniWidth, Y: CardArtMiniHeight},
	CardViewLarge:    {X: CardLargeWidth, Y: CardLargeHeight},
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

func (c *cardImageGeneration) pendingImages(view CardView) *imageLRU {
	if view == CardViewLarge {
		return &c.large
	}
	return &c.placeholders
}

func (c *cardImageGeneration) releasePlaceholders(entry *artworkEntry) {
	for i := range entry.views {
		slot := &entry.views[i]
		if !slot.ready && slot.element != nil {
			c.pendingImages(CardView(i)).Remove(slot.element)
			slot.element = nil
		}
	}
}

func (c *cardImageGeneration) retainArt(slot *cardImageView, img *ebiten.Image, view CardView) {
	slot.ready = true
	switch view {
	case CardViewFull:
		c.full.retain(slot, img)
	case CardViewLarge:
		c.large.retain(slot, img)
	default:
		c.variants.retain(slot, img)
	}
}

func (e *artworkEntry) needsLarge() bool {
	slot := &e.views[CardViewLarge]
	return !slot.ready && slot.live.Value() != nil
}

func (e *artworkEntry) hasPendingViews() bool {
	for i := range e.views {
		if !e.views[i].ready && e.views[i].live.Value() != nil {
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
	entry := c.entry(art.ID)
	slot := &entry.views[view]
	img := slot.live.Value()
	if img != nil && slot.ready {
		c.retainArt(slot, img, view)
		return img, nil
	}
	if img == nil {
		size := cardViewSizes[view]
		img = ebiten.NewImage(size.X, size.Y)
		slot.live = weak.Make(img)
		slot.ready = false
		if full := c.fullImage(entry); full != nil {
			drawCardView(img, full, view)
			if view != CardViewLarge {
				c.retainArt(slot, img, view)
				return img, nil
			}
		} else {
			c.drawPlaceholder(img, art.CardName, view)
		}
	}
	c.request(entry, art, true)
	if _, failed := c.retries[art.ID]; !failed {
		c.pendingImages(view).retain(slot, img)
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

func (c *cardImageGeneration) publish(entry *artworkEntry, img *image.RGBA, large *image.RGBA) {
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
			switch {
			case view != CardViewLarge:
				drawCardView(dst, full, view)
			case large != nil:
				dst.WritePixels(large.Pix)
			default:
				if !slot.ready {
					drawCardView(dst, full, view)
					c.large.retain(slot, dst)
				}
				continue
			}
			c.retainArt(slot, dst, view)
		}
	}
}

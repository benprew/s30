package domain

import (
	"bytes"
	"container/list"
	"context"
	"fmt"
	"image"
	"image/color"
	"iter"
	"maps"
	"net/http"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	_ "image/jpeg"
	_ "image/png"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/ui/fonts"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/draw"
)

const (
	cardImageMaxWorkers  = 4
	cardImageHTTPTimeout = 15 * time.Second
	cardImageRetryBase   = 5 * time.Second
	cardImageRetryMax    = 60 * time.Second
	cardImageUserAgent   = "Shandalar30/card-image-fetcher"
)

type artworkState uint8

const (
	artworkQueued artworkState = iota + 1
	artworkFetching
	artworkFailed
	artworkUnavailable
	artworkReady
)

type artworkEntry struct {
	views [len(cardViewSizes)]cardImageView
	state artworkState
	art   Artwork

	attempts  int
	nextRetry time.Time
	queueElem *list.Element
}

type decodedArtwork struct {
	id  string
	img *image.RGBA
}

// CardImageCache keeps workers and their results in the same generation.
type CardImageCache struct {
	active atomic.Pointer[cardImageGeneration]
	client atomic.Pointer[http.Client]
}

type cardImageGeneration struct {
	mu                           sync.RWMutex
	completed                    chan decodedArtwork
	ctx                          context.Context
	cancel                       context.CancelFunc
	queue                        list.List
	activeWorkers                int
	entries                      map[string]*artworkEntry
	sources                      cardImageIndex
	client                       *atomic.Pointer[http.Client]
	full, variants, placeholders imageLRU
	retries                      map[string]Artwork
	blankImage                   *ebiten.Image
}

// NewCardImageCache creates an empty cache with bounded background workers.
func NewCardImageCache() *CardImageCache {
	c := &CardImageCache{}
	c.client.Store(&http.Client{Timeout: cardImageHTTPTimeout})
	c.active.Store(c.newGeneration())
	return c
}

func (c *CardImageCache) newGeneration() *cardImageGeneration {
	ctx, cancel := context.WithCancel(context.Background())
	return &cardImageGeneration{
		ctx: ctx, cancel: cancel, client: &c.client,
		blankImage:   loadCardBlank(),
		full:         imageLRU{limit: cardImageLimit},
		variants:     imageLRU{limit: cardImageLimit},
		placeholders: imageLRU{limit: cardImageLimit},
		completed:    make(chan decodedArtwork, cardImageMaxWorkers*2),
		entries:      make(map[string]*artworkEntry),
		retries:      make(map[string]Artwork),
	}
}

func (c *CardImageCache) replace(next *cardImageGeneration) {
	c.active.Swap(next).cancel()
}

var defaultCardImageCache = NewCardImageCache()

// Get returns the cached full-size card image for id if present.
func (c *CardImageCache) Get(id string) (*ebiten.Image, bool) {
	img, _ := c.active.Load().lookup(id)
	return img, img != nil
}

func (c *cardImageGeneration) lookup(id string) (img *ebiten.Image, resolved bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry := c.entries[id]
	if entry == nil {
		return nil, false
	}
	if slot := &entry.views[CardViewFull]; slot.ready && slot.element != nil {
		c.full.MoveToFront(slot.element)
		return slot.element.Value.(retainedView).image, true
	}
	return nil, entry.state == artworkUnavailable
}

// Stats counts cached artwork images and generated placeholders.
func (c *CardImageCache) Stats() (cards, labeledPlaceholders int) { return c.active.Load().stats() }

func (c *cardImageGeneration) stats() (cards, labeledPlaceholders int) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.full.Len(), c.placeholders.Len()
}

func prepareArtwork(src image.Image) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, CardFullWidth, CardFullHeight))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
}

// Cache stores a decoded image under its artwork ID.
func (c *CardImageCache) Cache(id string, img image.Image) { c.active.Load().cache(id, img) }

func (c *cardImageGeneration) cache(id string, img image.Image) {
	ebitenImg := prepareArtwork(img)
	c.mu.Lock()
	c.setReadyLocked(id, ebitenImg, true)
	c.mu.Unlock()
}

// Enqueue schedules artwork fetches at the back of the shared queue.
func (c *CardImageCache) Enqueue(arts ...Artwork) {
	c.active.Load().enqueue(false, arts)
}

// EnqueuePriority schedules artwork fetches at the front of the shared queue.
func (c *CardImageCache) EnqueuePriority(arts ...Artwork) {
	c.active.Load().enqueue(true, arts)
}

// Clear cancels pending work and keeps the current sources.
func (c *CardImageCache) Clear() {
	old := c.active.Load()
	next := c.newGeneration()
	next.sources = old.sources
	c.replace(next)
}

// IndexEmbeddedArchive prepares the embedded archive for on-demand loading.
func (c *CardImageCache) IndexEmbeddedArchive() (int, error) {
	return c.installSources(nil, false)
}

// Reload publishes the new artwork only if all sources are valid.
func (c *CardImageCache) Reload() (int, error) { return c.installSources(CARDS, true) }

func (c *CardImageCache) installSources(cards []*Card, includeMod bool) (int, error) {
	sources, err := indexCardImages(cards, includeMod)
	if err != nil {
		return 0, err
	}
	next := c.newGeneration()
	next.sources = sources
	c.replace(next)
	return len(sources), nil
}

func (c *cardImageGeneration) enqueue(priority bool, arts []Artwork) {
	if len(arts) == 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.enqueueLocked(priority, arts)
}

func (c *cardImageGeneration) enqueueLocked(priority bool, arts []Artwork) {
	now := time.Now()

	for _, art := range arts {
		entry := c.entries[art.ID]
		if entry != nil {
			switch entry.state {
			case artworkReady:
				if element := entry.views[CardViewFull].element; element != nil {
					c.full.MoveToFront(element)
					continue
				}
			case artworkFetching, artworkUnavailable:
				continue
			case artworkQueued:
				if priority && entry.queueElem != nil {
					c.queue.MoveToFront(entry.queueElem)
				}
				continue
			case artworkFailed:
				if now.Before(entry.nextRetry) {
					continue
				}
			}
		} else {
			entry = &artworkEntry{}
			c.entries[art.ID] = entry
		}
		delete(c.retries, art.ID)
		entry.state = artworkQueued
		entry.art = art
		if priority {
			entry.queueElem = c.queue.PushFront(entry)
		} else {
			entry.queueElem = c.queue.PushBack(entry)
		}
	}
	spawn := min(c.queue.Len(), cardImageMaxWorkers-c.activeWorkers)
	c.activeWorkers += spawn
	for range spawn {
		go c.runWorker()
	}
}

func (c *cardImageGeneration) runWorker() {
	for {
		c.mu.Lock()
		if c.ctx.Err() != nil || c.queue.Len() == 0 {
			c.activeWorkers--
			c.mu.Unlock()
			return
		}
		front := c.queue.Front()
		entry := c.queue.Remove(front).(*artworkEntry)
		entry.queueElem = nil
		entry.state = artworkFetching
		art := entry.art
		c.mu.Unlock()

		c.fetchAndCache(art)
	}
}

func (c *cardImageGeneration) deliver(id string, img image.Image) {
	result := decodedArtwork{id, prepareArtwork(img)}
	select {
	case c.completed <- result:
	case <-c.ctx.Done():
	}
}

// UpdateCardImages applies completed work on the game thread.
func UpdateCardImages() { defaultCardImageCache.Update() }

// Update refreshes live images and retries failed requests while a screen holds a view.
func (c *CardImageCache) Update() { c.active.Load().update() }

func (c *cardImageGeneration) update() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for range len(c.completed) {
		result := <-c.completed
		c.setReadyLocked(result.id, result.img, false)
	}
	now := time.Now()
	for id, art := range c.retries {
		entry := c.entries[id]
		if now.Before(entry.nextRetry) {
			continue
		}
		delete(c.retries, id)
		if entry.hasViews() {
			c.enqueueLocked(true, []Artwork{art})
		}
	}
}

func (c *cardImageGeneration) setReadyLocked(id string, img *image.RGBA, overwrite bool) {
	entry := c.entries[id]
	if entry == nil {
		entry = &artworkEntry{}
		c.entries[id] = entry
	}
	if !overwrite && entry.state == artworkReady {
		return
	}
	if entry.queueElem != nil {
		c.queue.Remove(entry.queueElem)
		entry.queueElem = nil
	}
	delete(c.retries, id)
	entry.state = artworkReady
	entry.art = Artwork{}
	entry.attempts = 0
	entry.nextRetry = time.Time{}
	c.publish(entry, img)
}

func (c *cardImageGeneration) markUnavailable(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry := c.entries[id]
	if entry != nil && entry.state == artworkReady {
		return
	}
	if entry == nil {
		entry = &artworkEntry{}
		c.entries[id] = entry
	}
	if entry.queueElem != nil {
		c.queue.Remove(entry.queueElem)
		entry.queueElem = nil
	}
	entry.state = artworkUnavailable
	entry.art = Artwork{}
	entry.attempts = 0
	entry.nextRetry = time.Time{}
}

func (c *cardImageGeneration) recordTransientFailure(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	entry := c.entries[id]
	if entry != nil && entry.state == artworkReady {
		return
	}
	if entry == nil {
		entry = &artworkEntry{}
		c.entries[id] = entry
	}
	if entry.queueElem != nil {
		c.queue.Remove(entry.queueElem)
		entry.queueElem = nil
	}
	c.releasePlaceholders(entry)
	entry.state = artworkFailed
	c.retries[id] = entry.art
	entry.art = Artwork{}
	entry.attempts++
	shift := min(entry.attempts-1, 4)
	delay := min(cardImageRetryBase<<shift, cardImageRetryMax)
	entry.nextRetry = time.Now().Add(delay)
}

func (c *cardImageGeneration) fetchAndCache(card Artwork) {
	ctx := c.ctx
	if ctx.Err() != nil {
		return
	}
	id := card.ID
	if img, ok := c.sources.decode(id); ok {
		c.deliver(id, img)
		return
	}
	url := card.BorderCropURL
	if url == "" {
		url = card.PngURL
	}
	if url == "" {
		fmt.Printf("WARN: No image URL for card: %s\n", card.CardName)
		c.markUnavailable(id)
		return
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		fmt.Printf("WARN: Failed to create card image request for %s: %v\n", card.CardName, err)
		c.markUnavailable(id)
		return
	}
	req.Header.Set("User-Agent", cardImageUserAgent)
	req.Header.Set("Accept", "image/*")

	resp, err := c.client.Load().Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		fmt.Printf("WARN: Failed to fetch card image for %s: %v\n", card.CardName, err)
		c.recordTransientFailure(id)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		fmt.Printf("WARN: HTTP %d fetching card image for %s\n", resp.StatusCode, card.CardName)
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
			c.markUnavailable(id)
			return
		}
		c.recordTransientFailure(id)
		return
	}

	img, _, err := image.Decode(resp.Body)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		fmt.Printf("WARN: Failed to decode card image for %s: %v\n", card.CardName, err)
		c.recordTransientFailure(id)
		return
	}

	c.deliver(id, img)
}

func loadCardBlank() *ebiten.Image {
	if data, err := assets.ReadFile(assets.PathCardBlank); err == nil {
		if img, _, decodeErr := image.Decode(bytes.NewReader(data)); decodeErr == nil {
			return ebiten.NewImageFromImage(prepareArtwork(img))
		}
	}
	blank := ebiten.NewImage(CardFullWidth, CardFullHeight)
	blank.Fill(color.RGBA{R: 239, G: 225, B: 191, A: 255})
	return blank
}

func (c *cardImageGeneration) drawPlaceholder(img *ebiten.Image, name string, view CardView) {
	drawCardView(img, c.blankImage, view)
	bounds := img.Bounds()
	face := &text.GoTextFace{Source: fonts.MtgFont, Size: 14}
	w, h := text.Measure(name, face, 0)
	if maxWidth := float64(bounds.Dx()) * 0.82; w > maxWidth {
		face.Size *= maxWidth / w
		w, h = text.Measure(name, face, 0)
	}

	x := (float64(bounds.Dx()) - w) / 2
	y := (float64(bounds.Dy()) - h) / 2

	opts := text.DrawOptions{}
	opts.GeoM.Translate(x, y)
	opts.ColorScale.ScaleWithColor(color.Black)
	text.Draw(img, name, face, &opts)
}

// CardImageCacheStats counts cached artwork images and generated placeholders.
func CardImageCacheStats() (cards, labeledPlaceholders int) {
	return defaultCardImageCache.Stats()
}

// CacheCardImage stores a decoded image under its artwork ID.
func CacheCardImage(id string, img image.Image) {
	defaultCardImageCache.Cache(id, img)
}

// ClearCardImageCache clears all cached card images and cancels active and queued fetches.
func ClearCardImageCache() {
	defaultCardImageCache.Clear()
}

// IndexEmbeddedCardImages prepares the archive so the game can read each image when necessary.
func IndexEmbeddedCardImages() (int, error) {
	return defaultCardImageCache.IndexEmbeddedArchive()
}

// ReloadCardImages indexes the active artwork for on-demand loading.
func ReloadCardImages() (int, error) {
	return defaultCardImageCache.Reload()
}

// EnqueueCardImages schedules background artwork fetches on the shared queue.
func EnqueueCardImages(arts []Artwork) {
	defaultCardImageCache.Enqueue(arts...)
}

func resizeToWidthWithInterpolator(src image.Image, targetWidth int, scaler draw.Interpolator) image.Image {
	bounds := src.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	scale := float64(targetWidth) / float64(srcW)
	targetHeight := int(float64(srcH) * scale)
	dst := image.NewRGBA(image.Rect(0, 0, targetWidth, targetHeight))
	scaler.Scale(dst, dst.Bounds(), src, bounds, draw.Over, nil)
	return dst
}

type artworkCollector struct {
	seen map[string]struct{}
	list []Artwork
}

func (a *artworkCollector) add(art Artwork) {
	if _, ok := a.seen[art.ID]; ok {
		return
	}
	if a.seen == nil {
		a.seen = make(map[string]struct{})
	}
	a.seen[art.ID] = struct{}{}
	a.list = append(a.list, art)
}

func (a *artworkCollector) addPrintings(printings iter.Seq[*OwnedCard]) {
	for printing := range printings {
		if printing != nil && printing.Card() != nil {
			a.add(printing.Artwork())
		}
	}
}

// CollectPriorityCards returns the distinct artworks for owned and bonus cards.
func CollectPriorityCards(player *Player) []Artwork {
	if player == nil {
		return nil
	}
	var collector artworkCollector
	collector.addPrintings(maps.Keys(player.CardCollection))
	for _, card := range player.BonusDuelCards {
		if card != nil {
			collector.add(card.DefaultArtwork())
		}
	}
	return collector.list
}

// CollectShopArtworks returns the distinct artworks for a city's cards for sale.
func CollectShopArtworks(city *City) []Artwork {
	if city == nil {
		return nil
	}
	var collector artworkCollector
	collector.addPrintings(slices.Values(city.CardsForSale))
	return collector.list
}

// CollectCharacterArtworks returns the distinct artworks in a character's card collection.
func CollectCharacterArtworks(character *Character) []Artwork {
	if character == nil {
		return nil
	}
	var collector artworkCollector
	collector.addPrintings(maps.Keys(character.CardCollection))
	return collector.list
}

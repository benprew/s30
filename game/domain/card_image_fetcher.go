package domain

import (
	"bytes"
	"container/list"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"iter"
	"maps"
	"net/http"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	_ "image/jpeg"
	_ "image/png"

	"github.com/benprew/s30/assets"
	"github.com/benprew/s30/game/ui/fonts"
	"github.com/benprew/s30/internal/artworkstore"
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

type artworkEntry struct {
	views       [len(cardViewSizes)]cardImageView
	pending     *artworkRequest
	unavailable bool
}

type artworkRequest struct {
	art       Artwork
	queueElem *list.Element
	attempts  int
	wantLarge bool
}

type artworkRetry struct {
	request *artworkRequest
	due     time.Time
}

type artworkResult struct {
	request *artworkRequest
	img     *image.RGBA
	large   *image.RGBA
	err     error
}

var errArtworkUnavailable = errors.New("artwork unavailable")

// CardImageCache keeps workers and their results in the same generation.
type CardImageCache struct {
	active atomic.Pointer[cardImageGeneration]
	client atomic.Pointer[http.Client]
	store  atomic.Pointer[artworkstore.Store]
}

type cardImageGeneration struct {
	mu                           sync.RWMutex
	completed                    chan artworkResult
	ctx                          context.Context
	cancel                       context.CancelFunc
	queue                        list.List
	activeWorkers                int
	additions                    int
	entries                      map[string]*artworkEntry
	sources                      cardImageIndex
	client                       *atomic.Pointer[http.Client]
	store                        *atomic.Pointer[artworkstore.Store]
	full, variants, placeholders imageLRU
	large                        imageLRU
	retries                      map[string]artworkRetry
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
		ctx:          ctx,
		cancel:       cancel,
		client:       &c.client,
		store:        &c.store,
		blankImage:   loadCardBlank(),
		full:         imageLRU{limit: cardImageLimit},
		variants:     imageLRU{limit: cardImageLimit},
		large:        imageLRU{limit: largePreviewLimit},
		placeholders: imageLRU{limit: cardImageLimit},
		completed:    make(chan artworkResult, cardImageMaxWorkers*2),
		entries:      make(map[string]*artworkEntry),
		retries:      make(map[string]artworkRetry),
	}
}

func (c *CardImageCache) replace(next *cardImageGeneration) {
	c.active.Swap(next).cancel()
}

var defaultCardImageCache = NewCardImageCache()

// ConfigureCardImagePersistence enables best-effort storage of downloaded artwork.
func ConfigureCardImagePersistence(cacheRoot string) {
	store, err := artworkstore.Open(cacheRoot)
	if err != nil {
		fmt.Printf("WARN: open card image cache: %v\n", err)
		return
	}
	defaultCardImageCache.store.Store(&store)
}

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
	if img := c.fullImage(entry); img != nil {
		return img, true
	}
	return nil, entry.unavailable
}

func (c *cardImageGeneration) fullImage(entry *artworkEntry) *ebiten.Image {
	slot := &entry.views[CardViewFull]
	if !slot.ready || slot.element == nil {
		return nil
	}
	c.full.MoveToFront(slot.element)
	return slot.element.Value.(retainedView).image
}

// Stats counts cached artwork images and generated placeholders.
func (c *CardImageCache) Stats() (cards, labeledPlaceholders int) { return c.active.Load().stats() }

func (c *cardImageGeneration) stats() (cards, labeledPlaceholders int) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.full.Len(), c.placeholders.Len()
}

func prepareArtwork(src image.Image) *image.RGBA {
	return prepareArtworkSize(src, CardFullWidth, CardFullHeight)
}

func prepareArtworkSize(src image.Image, width, height int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Src, nil)
	return dst
}

// Cache stores a decoded image under its artwork ID.
func (c *CardImageCache) Cache(id string, img image.Image) { c.active.Load().cache(id, img) }

func (c *cardImageGeneration) cache(id string, img image.Image) {
	prepared := prepareArtwork(img)
	c.mu.Lock()
	defer c.mu.Unlock()
	entry := c.entry(id)
	if req := entry.pending; req != nil && req.queueElem != nil {
		c.queue.Remove(req.queueElem)
	}
	entry.pending = nil
	entry.unavailable = false
	delete(c.retries, id)
	var large *image.RGBA
	if entry.views[CardViewLarge].live.Value() != nil {
		large = prepareArtworkSize(img, CardLargeWidth, CardLargeHeight)
	}
	c.publish(entry, prepared, large)
}

func (c *cardImageGeneration) entry(id string) *artworkEntry {
	if entry := c.entries[id]; entry != nil {
		return entry
	}
	if c.additions == cardImageLimit {
		maps.DeleteFunc(c.entries, c.idle)
		c.additions = 0
	}
	c.additions++
	entry := &artworkEntry{}
	c.entries[id] = entry
	return entry
}

// Pending views must still receive their artwork after eviction.
func (c *cardImageGeneration) idle(id string, entry *artworkEntry) bool {
	if _, retry := c.retries[id]; retry || entry.pending != nil {
		return false
	}
	for i := range entry.views {
		if entry.views[i].element != nil {
			return false
		}
	}
	return true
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
	for _, art := range arts {
		entry := c.entry(art.ID)
		if c.fullImage(entry) == nil {
			c.request(entry, art, priority)
		}
	}
}

// The caller holds the generation lock for all queue changes.
func (c *cardImageGeneration) request(entry *artworkEntry, art Artwork, priority bool) {
	if entry.unavailable {
		return
	}
	if req := entry.pending; req != nil {
		if priority && req.queueElem != nil {
			c.queue.MoveToFront(req.queueElem)
		}
		return
	}
	retry, failed := c.retries[art.ID]
	if failed && time.Now().Before(retry.due) {
		return
	}
	req := &artworkRequest{art: art}
	if failed {
		req.attempts = retry.request.attempts
		delete(c.retries, art.ID)
	}
	entry.pending = req
	if priority {
		req.queueElem = c.queue.PushFront(req)
	} else {
		req.queueElem = c.queue.PushBack(req)
	}
	if c.activeWorkers < cardImageMaxWorkers {
		c.activeWorkers++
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
		req := c.queue.Remove(c.queue.Front()).(*artworkRequest)
		req.queueElem = nil
		// Freeze the requested size before the worker releases the queue lock.
		req.wantLarge = c.entries[req.art.ID].needsLarge()
		c.mu.Unlock()
		result := c.fetch(req)
		select {
		case c.completed <- result:
		case <-c.ctx.Done():
			return
		}
	}
}

// UpdateCardImages applies completed work on the game thread.
func UpdateCardImages() { defaultCardImageCache.Update() }

// Update retries failed requests while a screen holds a view.
func (c *CardImageCache) Update() { c.active.Load().update() }

func (c *cardImageGeneration) update() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for range len(c.completed) {
		c.finish(<-c.completed)
	}
	now := time.Now()
	for id, retry := range c.retries {
		if now.Before(retry.due) {
			continue
		}
		entry := c.entries[id]
		if entry.hasPendingViews() {
			c.request(entry, retry.request.art, true)
		} else {
			delete(c.retries, id)
		}
	}
}

func (c *cardImageGeneration) finish(result artworkResult) {
	req := result.request
	id := req.art.ID
	entry := c.entries[id]
	// A direct replacement can supersede a request before its result arrives.
	if entry == nil || entry.pending != req {
		return
	}
	entry.pending = nil
	switch {
	case result.err == nil:
		c.publish(entry, result.img, result.large)
		// A preview can be requested after the worker has already started a preload.
		if entry.needsLarge() {
			c.request(entry, req.art, true)
		}
	case errors.Is(result.err, errArtworkUnavailable):
		entry.unavailable = true
	default:
		c.releasePlaceholders(entry)
		delay := min(cardImageRetryBase<<min(req.attempts, 4), cardImageRetryMax)
		req.attempts++
		c.retries[id] = artworkRetry{request: req, due: time.Now().Add(delay)}
		fmt.Printf("WARN: fetch artwork %s: %v\n", id, result.err)
	}
}

func (c *cardImageGeneration) fetch(req *artworkRequest) artworkResult {
	img, ok := c.sources.decode(req.art.ID)
	if !ok {
		var err error
		img, err = c.download(req.art)
		if err != nil {
			return artworkResult{request: req, err: err}
		}
	}
	var large *image.RGBA
	if req.wantLarge {
		large = prepareArtworkSize(img, CardLargeWidth, CardLargeHeight)
	}
	return artworkResult{request: req, img: prepareArtwork(img), large: large}
}

func (c *cardImageGeneration) download(card Artwork) (image.Image, error) {
	url := card.BorderCropURL
	if url == "" {
		url = card.PngURL
	}
	if url == "" {
		return nil, errArtworkUnavailable
	}
	req, err := http.NewRequestWithContext(c.ctx, http.MethodGet, url, nil)
	if err != nil || req.URL.Host == "" || (req.URL.Scheme != "http" && req.URL.Scheme != "https") {
		return nil, errArtworkUnavailable
	}
	store := c.store.Load()
	if store != nil {
		if data, readErr := (*store).Get(url); readErr == nil {
			if img, _, decodeErr := image.Decode(bytes.NewReader(data)); decodeErr == nil {
				return img, nil
			}
		}
	}
	setCardImageRequestHeaders(req, runtime.GOOS)
	resp, err := c.client.Load().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotFound, http.StatusGone:
		return nil, errArtworkUnavailable
	case http.StatusOK:
		if resp.ContentLength > artworkstore.MaxImageBytes {
			return nil, errArtworkUnavailable
		}
		data, err := artworkstore.ReadImage(resp.Body)
		if errors.Is(err, artworkstore.ErrTooLarge) {
			return nil, errArtworkUnavailable
		}
		if err != nil {
			return nil, err
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err == nil && store != nil {
			_ = (*store).Put(url, data)
		}
		return img, err
	default:
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
}

func setCardImageRequestHeaders(req *http.Request, goos string) {
	// Browser fetch sends a CORS preflight for a custom User-Agent header, which Scryfall rejects with HTTP 403.
	if goos != "js" {
		req.Header.Set("User-Agent", cardImageUserAgent)
	}
	req.Header.Set("Accept", "image/*")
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

// ClearCardImageCache clears in-memory images and cancels active and queued fetches.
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

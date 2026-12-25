package domain

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"path"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/benprew/s30/game/ui/fonts"
	"golang.org/x/image/draw"
)

func indexTestArchive(t *testing.T, data []byte) {
	t.Helper()
	g := defaultCardImageCache.newGeneration()
	g.sources = make(cardImageIndex)
	if err := g.sources.addArchive(data); err != nil {
		t.Fatal(err)
	}
	defaultCardImageCache.replace(g)
	t.Cleanup(func() { defaultCardImageCache.replace(defaultCardImageCache.newGeneration()) })
}

func fetchAndCacheArtwork(card Artwork) {
	g := defaultCardImageCache.active.Load()
	req := &artworkRequest{art: card}
	g.entry(card.ID).pending = req
	g.finish(g.fetch(req))
}

func TestArchiveLoadsRequestedImages(t *testing.T) {
	ClearCardImageCache()
	t.Cleanup(ClearCardImageCache)

	archive := cardImageArchive(t, map[string]image.Image{
		"tst-1-200-first-card.jpg":   solidCardImage(color.RGBA{R: 0xff, A: 0xff}),
		"tst-2-200-second-card.jpeg": solidCardImage(color.RGBA{G: 0xff, A: 0xff}),
	})

	indexTestArchive(t, archive)
	if count, _ := CardImageCacheStats(); count != 0 {
		t.Fatal("archive decoded before first lookup")
	}
	for _, id := range []string{"tst-1-first-card", "tst-2-second-card"} {
		fetchAndCacheArtwork(Artwork{ID: id})
		cached, ok := defaultCardImageCache.Get(id)
		if !ok {
			t.Errorf("card image %q was not cached", id)
			continue
		}
		if got := cached.Bounds(); got.Dx() != CardFullWidth {
			t.Errorf("cached image %q width = %d, want %d", id, got.Dx(), CardFullWidth)
		}
	}
}

func TestFetchAndCacheCardImageUsesURLWhenImageIsMissing(t *testing.T) {
	ClearCardImageCache()
	t.Cleanup(ClearCardImageCache)

	var requests atomic.Int32
	withCardImageTransport(t, func(_ *http.Request) (*http.Response, error) {
		requests.Add(1)
		return jpegHTTPResponse(t, color.RGBA{B: 0xff, A: 0xff}), nil
	})

	card := Artwork{
		CardName:      "Remote Card",
		BorderCropURL: "https://example.test/tst-3-remote-card",
		ID:            "tst-3-remote-card",
	}
	fetchAndCacheArtwork(card)

	if requests.Load() != 1 {
		t.Fatalf("HTTP requests = %d, want 1", requests.Load())
	}
	if _, ok := defaultCardImageCache.Get(card.ID); !ok {
		t.Fatal("downloaded card image was not cached")
	}
}

func TestEnqueueCardImagesFetchesRequestedCards(t *testing.T) {
	var requests atomic.Int32
	withCardImageTransport(t, func(_ *http.Request) (*http.Response, error) {
		requests.Add(1)
		return jpegHTTPResponse(t, color.RGBA{B: 0xff, A: 0xff}), nil
	})

	priority := []Artwork{
		{
			CardName:      "Priority 1",
			BorderCropURL: "https://example.test/tst-p1",
			ID:            "tst-p1",
		},
		{
			CardName:      "Priority 2",
			BorderCropURL: "https://example.test/tst-p2",
			ID:            "tst-p2",
		},
		{
			CardName:      "Priority 1",
			BorderCropURL: "https://example.test/tst-p1",
			ID:            "tst-p1",
		},
	}

	synctest.Test(t, func(t *testing.T) {
		ClearCardImageCache()
		t.Cleanup(ClearCardImageCache)
		EnqueueCardImages(priority)
		synctest.Wait()
		UpdateCardImages()

		if requests.Load() != 2 {
			t.Fatalf("HTTP requests = %d, want 2", requests.Load())
		}
		if _, ok := defaultCardImageCache.Get("tst-p1"); !ok {
			t.Fatal("priority card 1 was not cached")
		}
		if _, ok := defaultCardImageCache.Get("tst-p2"); !ok {
			t.Fatal("priority card 2 was not cached")
		}
	})
}

func TestCollectPriorityCardsOnlyIncludesPlayerCards(t *testing.T) {
	playerCard1 := &Card{CardName: "Player Card 1", Artworks: []Artwork{{ID: "player-card-1", CardName: "Player Card 1"}}}
	playerCard2 := &Card{CardName: "Player Card 2", Artworks: []Artwork{{ID: "player-card-2", CardName: "Player Card 2"}}}
	bonusCard := &Card{CardName: "Bonus Card", Artworks: []Artwork{{ID: "bonus-card", CardName: "Bonus Card"}}}

	collection := NewCardCollection()
	collection.AddCard(playerCard1, 4, 0)
	collection.AddCard(playerCard2, 2, 1)

	player := &Player{
		Character: Character{
			CardCollection: collection,
		},
		BonusDuelCards: []*Card{bonusCard},
	}

	priority := CollectPriorityCards(player)

	if len(priority) != 3 {
		t.Fatalf("CollectPriorityCards() returned %d cards, want 3", len(priority))
	}

	seen := make(map[string]bool)
	for _, c := range priority {
		seen[c.ID] = true
	}

	for _, wantID := range []string{"player-card-1", "player-card-2", "bonus-card"} {
		if !seen[wantID] {
			t.Errorf("missing expected card ID %q in priority cards", wantID)
		}
	}
}

func TestCollectPriorityCardsNilPlayer(t *testing.T) {
	if got := CollectPriorityCards(nil); got != nil {
		t.Fatalf("CollectPriorityCards(nil) = %v, want nil", got)
	}
}

func TestCollectShopAndCharacterArtworks(t *testing.T) {
	c1 := &Card{CardName: "Shop Card 1", Artworks: []Artwork{{ID: "shop-1", CardName: "Shop Card 1"}}}
	c2 := &Card{CardName: "Shop Card 2", Artworks: []Artwork{{ID: "shop-2", CardName: "Shop Card 2"}}}

	if got := CollectShopArtworks(nil); got != nil {
		t.Fatalf("CollectShopArtworks(nil) = %v, want nil", got)
	}
	city := &City{CardsForSale: ShopStock{c1.Printing("shop-1"), c1.Printing("shop-1"), c2.Printing("shop-2")}}
	shopArts := CollectShopArtworks(city)
	if len(shopArts) != 2 {
		t.Fatalf("CollectShopArtworks() = %d artworks, want 2", len(shopArts))
	}

	if got := CollectCharacterArtworks(nil); got != nil {
		t.Fatalf("CollectCharacterArtworks(nil) = %v, want nil", got)
	}
	cc := NewCardCollection()
	cc.AddCard(c1, 4, 0)
	cc.AddCard(c2, 2, 0)
	charArts := CollectCharacterArtworks(&Character{CardCollection: cc})
	if len(charArts) != 2 {
		t.Fatalf("CollectCharacterArtworks() = %d artworks, want 2", len(charArts))
	}

	shopWithNils := &City{CardsForSale: ShopStock{nil, &OwnedCard{}, c1.Printing("shop-1")}}
	if got := CollectShopArtworks(shopWithNils); len(got) != 1 || got[0].ID != "shop-1" {
		t.Fatalf("CollectShopArtworks(with nils) = %v, want only shop-1", got)
	}
	playerWithDupBonus := &Player{
		Character:      Character{CardCollection: cc},
		BonusDuelCards: []*Card{nil, c1},
	}
	if got := CollectPriorityCards(playerWithDupBonus); len(got) != 2 {
		t.Fatalf("CollectPriorityCards(with duplicate bonus) = %d artworks, want 2", len(got))
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func jpegHTTPResponse(t *testing.T, fill color.Color) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, solidCardImage(fill), nil); err != nil {
		t.Fatalf("encode jpeg: %v", err)
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"image/jpeg"}},
		Body:       io.NopCloser(bytes.NewReader(buf.Bytes())),
	}
}

func withCacheTransport(t *testing.T, cache *CardImageCache, fn roundTripFunc) {
	t.Helper()
	prev := cache.client.Load()
	clone := *prev
	clone.Transport = fn
	cache.client.Store(&clone)
	t.Cleanup(func() { cache.client.Store(prev) })
}

func withCardImageTransport(t *testing.T, fn roundTripFunc) {
	t.Helper()
	withCacheTransport(t, defaultCardImageCache, fn)
}

func TestWithCardImageTransportLeavesDefaultTransportUntouched(t *testing.T) {
	before := http.DefaultTransport
	withCardImageTransport(t, func(_ *http.Request) (*http.Response, error) {
		return jpegHTTPResponse(t, color.RGBA{R: 0xff, A: 0xff}), nil
	})
	if http.DefaultTransport != before {
		t.Fatal("injecting cache transport must not replace http.DefaultTransport")
	}
}

func TestEnqueueCardImagesCancelsOnCacheClear(t *testing.T) {
	var requests atomic.Int32
	var canceled atomic.Int32
	withCardImageTransport(t, func(req *http.Request) (*http.Response, error) {
		requests.Add(1)
		<-req.Context().Done()
		canceled.Add(1)
		return nil, req.Context().Err()
	})

	priority := make([]Artwork, 8)
	for i := range priority {
		id := "old-mod-card-" + string(rune('a'+i))
		priority[i] = Artwork{
			ID:            id,
			CardName:      id,
			BorderCropURL: "https://example.test/" + id,
		}
	}

	synctest.Test(t, func(t *testing.T) {
		ClearCardImageCache()
		t.Cleanup(ClearCardImageCache)
		EnqueueCardImages(priority)
		synctest.Wait()
		UpdateCardImages()
		ClearCardImageCache()
		synctest.Wait()
		UpdateCardImages()
	})

	if canceled.Load() == 0 {
		t.Fatal("expected in-flight fetch context to be canceled on cache clear")
	}
	if got := requests.Load(); got >= int32(len(priority)) {
		t.Fatalf("HTTP requests = %d, want fewer than %d after cache clear", got, len(priority))
	}
	if cards, _ := CardImageCacheStats(); cards != 0 {
		t.Fatalf("cached %d stale card images after cache clear, want 0", cards)
	}
}

func TestEnqueueAndOnDemandFetchDeduplicateRequests(t *testing.T) {
	t.Run("enqueue blocks duplicate on-demand fetch", func(t *testing.T) {
		var requests atomic.Int32
		art := Artwork{
			ID:            "dedup-enqueue-first",
			CardName:      "Dedup Enqueue First",
			BorderCropURL: "https://example.test/dedup-enqueue-first",
		}

		synctest.Test(t, func(t *testing.T) {
			ClearCardImageCache()
			t.Cleanup(ClearCardImageCache)

			release := make(chan struct{})
			withCardImageTransport(t, func(_ *http.Request) (*http.Response, error) {
				requests.Add(1)
				<-release
				return jpegHTTPResponse(t, color.RGBA{G: 0xff, A: 0xff}), nil
			})

			EnqueueCardImages([]Artwork{art})
			synctest.Wait()
			UpdateCardImages()

			if _, err := art.CardImage(CardViewFull); err != nil {
				t.Fatalf("CardImage() error = %v", err)
			}
			close(release)
			synctest.Wait()
			UpdateCardImages()

			if got := requests.Load(); got != 1 {
				t.Fatalf("HTTP requests = %d, want 1", got)
			}
			if !art.ImageLoaded() {
				t.Fatal("expected artwork to be cached after fetch completes")
			}
		})
	})

	t.Run("on-demand fetch blocks duplicate enqueue", func(t *testing.T) {
		var requests atomic.Int32
		art := Artwork{
			ID:            "dedup-ondemand-first",
			CardName:      "Dedup OnDemand First",
			BorderCropURL: "https://example.test/dedup-ondemand-first",
		}

		synctest.Test(t, func(t *testing.T) {
			ClearCardImageCache()
			t.Cleanup(ClearCardImageCache)

			release := make(chan struct{})
			withCardImageTransport(t, func(_ *http.Request) (*http.Response, error) {
				requests.Add(1)
				<-release
				return jpegHTTPResponse(t, color.RGBA{B: 0xff, A: 0xff}), nil
			})

			if _, err := art.CardImage(CardViewFull); err != nil {
				t.Fatalf("CardImage() error = %v", err)
			}
			synctest.Wait()
			UpdateCardImages()

			EnqueueCardImages([]Artwork{art})
			close(release)
			synctest.Wait()
			UpdateCardImages()

			if got := requests.Load(); got != 1 {
				t.Fatalf("HTTP requests = %d, want 1", got)
			}
			if !art.ImageLoaded() {
				t.Fatal("expected artwork to be cached after fetch completes")
			}
		})
	})
}

func TestStaleOnDemandFetchCancelledOnCacheClear(t *testing.T) {
	ClearCardImageCache()
	t.Cleanup(ClearCardImageCache)

	var canceled atomic.Bool
	started := make(chan struct{})
	var startOnce sync.Once
	done := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseAll := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseAll)

	withCardImageTransport(t, func(req *http.Request) (*http.Response, error) {
		startOnce.Do(func() { close(started) })
		defer close(done)
		select {
		case <-req.Context().Done():
			canceled.Store(true)
			return nil, req.Context().Err()
		case <-release:
			return jpegHTTPResponse(t, color.RGBA{R: 0xff, A: 0xff}), nil
		}
	})

	art := Artwork{
		ID:            "stale-ondemand-card",
		CardName:      "Stale OnDemand Card",
		BorderCropURL: "https://example.test/stale-ondemand-card",
	}

	if _, err := art.CardImage(CardViewFull); err != nil {
		t.Fatalf("CardImage() error = %v", err)
	}
	<-started
	ClearCardImageCache()

	select {
	case <-done:
	case <-time.After(200 * time.Millisecond):
		releaseAll()
		<-done
	}

	if !canceled.Load() {
		t.Fatal("expected on-demand fetch context to be canceled on cache clear")
	}
	if cards, _ := CardImageCacheStats(); cards != 0 {
		t.Fatalf("cached %d stale card images after cache clear, want 0", cards)
	}
}

func TestEnqueueCardImagesImmediateClearCancels(t *testing.T) {
	t.Cleanup(ClearCardImageCache)

	withCardImageTransport(t, func(req *http.Request) (*http.Response, error) {
		<-req.Context().Done()
		return nil, req.Context().Err()
	})

	art := Artwork{
		ID:            "async-preload-card",
		CardName:      "Async Preload Card",
		BorderCropURL: "https://example.test/async-preload-card",
	}

	synctest.Test(t, func(t *testing.T) {
		ClearCardImageCache()
		EnqueueCardImages([]Artwork{art})
		ClearCardImageCache()
		synctest.Wait()
		UpdateCardImages()
	})

	if cards, _ := CardImageCacheStats(); cards != 0 {
		t.Fatalf("cached %d stale card images after cache clear, want 0", cards)
	}
}

func TestTransientHTTPFailureRetriesAndDoesNotCacheBlank(t *testing.T) {
	t.Cleanup(ClearCardImageCache)

	var attempts atomic.Int32
	var gotUserAgent atomic.Value
	withCardImageTransport(t, func(req *http.Request) (*http.Response, error) {
		gotUserAgent.Store(req.Header.Get("User-Agent"))
		if attempts.Add(1) == 1 {
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Body:       io.NopCloser(bytes.NewReader(nil)),
			}, nil
		}
		return jpegHTTPResponse(t, color.RGBA{G: 0xff, A: 0xff}), nil
	})

	art := Artwork{
		ID:            "transient-retry-card",
		CardName:      "Transient Retry Card",
		BorderCropURL: "https://example.test/transient-retry-card",
	}

	synctest.Test(t, func(t *testing.T) {
		ClearCardImageCache()
		if _, err := art.CardImage(CardViewFull); err != nil {
			t.Fatalf("first CardImage() error = %v", err)
		}
		synctest.Wait()
		UpdateCardImages()

		if art.ImageLoaded() {
			t.Fatal("transient HTTP 503 must not permanently cache a blank card")
		}
		if got, _ := gotUserAgent.Load().(string); runtime.GOOS != "js" && got == "" {
			t.Fatal("expected non-empty User-Agent header on card image HTTP request")
		}

		// Calling again before the retry backoff must not issue another request.
		if _, err := art.CardImage(CardViewFull); err != nil {
			t.Fatalf("second CardImage() error = %v", err)
		}
		synctest.Wait()
		UpdateCardImages()
		if attempts.Load() != 1 {
			t.Fatalf("attempts during backoff = %d, want 1", attempts.Load())
		}

		// After the retry window elapses, the next request retries and succeeds.
		time.Sleep(10 * time.Second)
		if _, err := art.CardImage(CardViewFull); err != nil {
			t.Fatalf("retry CardImage() error = %v", err)
		}
		synctest.Wait()
		UpdateCardImages()
		if attempts.Load() != 2 {
			t.Fatalf("attempts after backoff = %d, want 2", attempts.Load())
		}
		if !art.ImageLoaded() {
			t.Fatal("expected card image to load after transient failure cleared")
		}
		ClearCardImageCache()
	})
}

func TestTransientHTTPFailurePreservesExponentialBackoff(t *testing.T) {
	var attempts atomic.Int32
	withCardImageTransport(t, func(_ *http.Request) (*http.Response, error) {
		if attempts.Add(1) <= 2 {
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Body:       io.NopCloser(bytes.NewReader(nil)),
			}, nil
		}
		return jpegHTTPResponse(t, color.RGBA{G: 0xff, A: 0xff}), nil
	})

	art := Artwork{
		ID:            "backoff-card",
		CardName:      "Backoff Card",
		BorderCropURL: "https://example.test/backoff-card",
	}

	synctest.Test(t, func(t *testing.T) {
		ClearCardImageCache()
		t.Cleanup(ClearCardImageCache)
		EnqueueCardImages([]Artwork{art})
		synctest.Wait()
		UpdateCardImages()

		time.Sleep(cardImageRetryBase)
		EnqueueCardImages([]Artwork{art})
		synctest.Wait()
		UpdateCardImages()
		if attempts.Load() != 2 {
			t.Fatalf("attempts after first backoff = %d, want 2", attempts.Load())
		}

		// The second failure doubles the backoff to 2*cardImageRetryBase.
		time.Sleep(cardImageRetryBase)
		EnqueueCardImages([]Artwork{art})
		synctest.Wait()
		UpdateCardImages()
		if attempts.Load() != 2 {
			t.Fatalf("attempts during doubled backoff = %d, want 2", attempts.Load())
		}

		time.Sleep(cardImageRetryBase)
		EnqueueCardImages([]Artwork{art})
		synctest.Wait()
		UpdateCardImages()
		if attempts.Load() != 3 {
			t.Fatalf("attempts after doubled backoff = %d, want 3", attempts.Load())
		}
		if !art.ImageLoaded() {
			t.Fatal("expected card image to load after third attempt")
		}
	})
}

func TestCacheRemovesQueuedArtworkFromQueue(t *testing.T) {
	var fetchedQueued atomic.Bool
	arts := []Artwork{
		{ID: "busy-1", CardName: "Busy 1", BorderCropURL: "https://example.test/busy-1"},
		{ID: "busy-2", CardName: "Busy 2", BorderCropURL: "https://example.test/busy-2"},
		{ID: "busy-3", CardName: "Busy 3", BorderCropURL: "https://example.test/busy-3"},
		{ID: "busy-4", CardName: "Busy 4", BorderCropURL: "https://example.test/busy-4"},
		{ID: "queued-direct-cache", CardName: "Queued", BorderCropURL: "https://example.test/queued-direct-cache"},
	}

	synctest.Test(t, func(t *testing.T) {
		ClearCardImageCache()
		t.Cleanup(ClearCardImageCache)

		release := make(chan struct{})
		withCardImageTransport(t, func(req *http.Request) (*http.Response, error) {
			id := path.Base(req.URL.Path)
			if id == "queued-direct-cache" {
				fetchedQueued.Store(true)
				return jpegHTTPResponse(t, color.RGBA{R: 0xff, A: 0xff}), nil
			}
			<-release
			return jpegHTTPResponse(t, color.RGBA{B: 0xff, A: 0xff}), nil
		})

		EnqueueCardImages(arts)
		synctest.Wait()
		UpdateCardImages()

		CacheCardImage("queued-direct-cache", solidCardImage(color.RGBA{G: 0xff, A: 0xff}))
		close(release)
		synctest.Wait()
		UpdateCardImages()

		if fetchedQueued.Load() {
			t.Fatal("directly cached artwork was still fetched from the queue")
		}
		if _, ok := defaultCardImageCache.Get("queued-direct-cache"); !ok {
			t.Fatal("directly cached artwork is missing from cache")
		}
	})
}

func TestPermanentHTTP404MarksUnavailableWithoutWorkerPlaceholder(t *testing.T) {
	ClearCardImageCache()
	t.Cleanup(ClearCardImageCache)

	var attempts atomic.Int32
	withCardImageTransport(t, func(req *http.Request) (*http.Response, error) {
		attempts.Add(1)
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Body:       io.NopCloser(bytes.NewReader(nil)),
		}, nil
	})

	art := Artwork{
		ID:            "missing-404-card",
		CardName:      "Missing Card",
		BorderCropURL: "https://example.test/missing-404-card",
	}

	fetchAndCacheArtwork(art)

	if _, ok := defaultCardImageCache.Get(art.ID); ok {
		t.Fatal("expected HTTP 404 not to store a placeholder in the decoded image cache")
	}
	if !art.ImageLoaded() {
		t.Fatal("expected HTTP 404 to resolve the artwork as permanently unavailable")
	}
	if _, blanks := CardImageCacheStats(); blanks != 0 {
		t.Fatalf("worker generated %d labeled placeholders, want 0", blanks)
	}

	got, err := art.CardImage(CardViewFull)
	if err != nil {
		t.Fatalf("CardImage() error = %v", err)
	}
	if _, blanks := CardImageCacheStats(); got == nil || blanks != 1 {
		t.Fatal("expected UI CardImage() to return labeledBlankCard for unavailable artwork")
	}
	if attempts.Load() != 1 {
		t.Fatalf("attempts = %d, want 1", attempts.Load())
	}
}

func TestStale404AfterClearDoesNotPopulatePlaceholdersOrUnavailable(t *testing.T) {
	t.Cleanup(ClearCardImageCache)

	synctest.Test(t, func(t *testing.T) {
		ClearCardImageCache()
		t.Cleanup(ClearCardImageCache)

		release := make(chan struct{})
		withCardImageTransport(t, func(_ *http.Request) (*http.Response, error) {
			<-release
			return &http.Response{
				StatusCode: http.StatusNotFound,
				Body:       io.NopCloser(bytes.NewReader(nil)),
			}, nil
		})

		art := Artwork{
			ID:            "stale-404-card",
			CardName:      "Stale 404 Card",
			BorderCropURL: "https://example.test/stale-404-card",
		}
		EnqueueCardImages([]Artwork{art})
		synctest.Wait()
		UpdateCardImages()

		ClearCardImageCache()
		close(release)
		synctest.Wait()
		UpdateCardImages()

		cards, blanks := CardImageCacheStats()
		if cards != 0 || blanks != 0 {
			t.Fatalf("after stale 404: cards=%d blanks=%d, want 0, 0", cards, blanks)
		}
		if art.ImageLoaded() {
			t.Fatal("stale 404 must not mark artwork unavailable in the new session")
		}
	})
}

func TestWorker404DoesNotRaceWithFontReload(t *testing.T) {
	ClearCardImageCache()
	t.Cleanup(ClearCardImageCache)

	withCardImageTransport(t, func(_ *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusNotFound,
			Body:       io.NopCloser(bytes.NewReader(nil)),
		}, nil
	})

	arts := make([]Artwork, 16)
	for i := range arts {
		id := "font-race-" + string(rune('a'+i))
		arts[i] = Artwork{ID: id, CardName: id, BorderCropURL: "https://example.test/" + id}
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for range 5 {
			if err := fonts.Reload(); err != nil {
				t.Errorf("fonts.Reload() error = %v", err)
				return
			}
		}
	}()

	EnqueueCardImages(arts)
	wg.Wait()
	ClearCardImageCache()
}

func TestCardImageCacheBoundsWorkersAcrossMixedFetches(t *testing.T) {
	ClearCardImageCache()
	t.Cleanup(ClearCardImageCache)

	var inFlight atomic.Int32
	var maxInFlight atomic.Int32
	started := make(chan struct{}, 20)
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseAll := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseAll)

	withCardImageTransport(t, func(req *http.Request) (*http.Response, error) {
		cur := inFlight.Add(1)
		for {
			prev := maxInFlight.Load()
			if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
				break
			}
		}
		started <- struct{}{}
		select {
		case <-req.Context().Done():
			inFlight.Add(-1)
			return nil, req.Context().Err()
		case <-release:
			inFlight.Add(-1)
			return jpegHTTPResponse(t, color.RGBA{G: 0xff, A: 0xff}), nil
		}
	})

	preload := make([]Artwork, 6)
	for i := range preload {
		id := "bound-preload-" + string(rune('a'+i))
		preload[i] = Artwork{ID: id, CardName: id, BorderCropURL: "https://example.test/" + id}
	}
	EnqueueCardImages(preload)

	for i := range 6 {
		id := "bound-ondemand-" + string(rune('a'+i))
		art := Artwork{ID: id, CardName: id, BorderCropURL: "https://example.test/" + id}
		if _, err := art.CardImage(CardViewFull); err != nil {
			t.Fatalf("CardImage(%q) error = %v", id, err)
		}
	}

	for range 4 {
		<-started
	}
	time.Sleep(25 * time.Millisecond)
	gotMax := maxInFlight.Load()
	releaseAll()
	ClearCardImageCache()

	if gotMax > 4 {
		t.Fatalf("max concurrent HTTP fetches = %d, want <= 4", gotMax)
	}
}

func TestCardImageCachePrioritizesOnDemandOverQueuedPreload(t *testing.T) {
	ClearCardImageCache()
	t.Cleanup(ClearCardImageCache)

	initialFull := make(chan struct{}, 4)
	releaseInitial := make(chan struct{})
	releaseRest := make(chan struct{})
	var closeInitialOnce sync.Once
	var closeRestOnce sync.Once
	t.Cleanup(func() {
		closeInitialOnce.Do(func() { close(releaseInitial) })
		closeRestOnce.Do(func() { close(releaseRest) })
	})

	fetched := make(chan string, 10)
	var firstFreed atomic.Bool

	withCardImageTransport(t, func(req *http.Request) (*http.Response, error) {
		id := path.Base(req.URL.Path)
		if id[0] == '0' {
			initialFull <- struct{}{}
			if firstFreed.CompareAndSwap(false, true) {
				select {
				case <-req.Context().Done():
					return nil, req.Context().Err()
				case <-releaseInitial:
				}
			} else {
				select {
				case <-req.Context().Done():
					return nil, req.Context().Err()
				case <-releaseRest:
				}
			}
			return jpegHTTPResponse(t, color.RGBA{B: 0xff, A: 0xff}), nil
		}
		fetched <- id
		return jpegHTTPResponse(t, color.RGBA{B: 0xff, A: 0xff}), nil
	})

	preload := []Artwork{
		{ID: "0-busy-1", CardName: "Busy 1", BorderCropURL: "https://example.test/0-busy-1"},
		{ID: "0-busy-2", CardName: "Busy 2", BorderCropURL: "https://example.test/0-busy-2"},
		{ID: "0-busy-3", CardName: "Busy 3", BorderCropURL: "https://example.test/0-busy-3"},
		{ID: "0-busy-4", CardName: "Busy 4", BorderCropURL: "https://example.test/0-busy-4"},
		{ID: "1-bg-1", CardName: "BG 1", BorderCropURL: "https://example.test/1-bg-1"},
		{ID: "1-bg-2", CardName: "BG 2", BorderCropURL: "https://example.test/1-bg-2"},
	}
	EnqueueCardImages(preload)

	for range 4 {
		<-initialFull
	}

	urgent := Artwork{ID: "2-urgent", CardName: "Urgent", BorderCropURL: "https://example.test/2-urgent"}
	if _, err := urgent.CardImage(CardViewFull); err != nil {
		t.Fatalf("CardImage(urgent) error = %v", err)
	}

	// Promote an already-queued preload card ahead of 1-bg-1.
	if _, err := preload[5].CardImage(CardViewFull); err != nil {
		t.Fatalf("CardImage(promoted) error = %v", err)
	}

	// Unblock only one worker so it drains the queue sequentially in strict priority order.
	closeInitialOnce.Do(func() { close(releaseInitial) })

	wantOrder := []string{"1-bg-2", "2-urgent", "1-bg-1"}
	gotOrder := make([]string, 0, len(wantOrder))
	for range wantOrder {
		select {
		case id := <-fetched:
			gotOrder = append(gotOrder, id)
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for fetches; got %v", gotOrder)
		}
	}

	closeRestOnce.Do(func() { close(releaseRest) })

	for i, want := range wantOrder {
		if gotOrder[i] != want {
			t.Fatalf("fetch order = %v, want %v", gotOrder, wantOrder)
		}
	}
}

func cardImageArchive(t *testing.T, images map[string]image.Image) []byte {
	t.Helper()

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for name, img := range images {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatalf("create ZIP entry: %v", err)
		}
		var encodeErr error
		switch path.Ext(name) {
		case ".jpg", ".jpeg":
			encodeErr = jpeg.Encode(entry, img, nil)
		default:
			encodeErr = png.Encode(entry, img)
		}
		if encodeErr != nil {
			t.Fatalf("encode ZIP entry: %v", encodeErr)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close ZIP: %v", err)
	}
	return buffer.Bytes()
}

func solidCardImage(fill color.Color) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, CardFullWidth, 342))
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			img.Set(x, y, fill)
		}
	}
	return img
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

func TestResizeToWidthWithInterpolators(t *testing.T) {
	const srcW, srcH = 488, 680
	const targetWidth = CardFullWidth
	expectedHeight := srcH * targetWidth / srcW

	srcImg := generateTestCardImage(srcW, srcH)
	methods := []struct {
		name   string
		scaler draw.Interpolator
	}{
		{"CatmullRom", draw.CatmullRom},
		{"BiLinear", draw.BiLinear},
		{"ApproxBiLinear", draw.ApproxBiLinear},
		{"NearestNeighbor", draw.NearestNeighbor},
	}

	for _, m := range methods {
		t.Run(m.name, func(t *testing.T) {
			out := resizeToWidthWithInterpolator(srcImg, targetWidth, m.scaler)
			if out.Bounds().Dx() != targetWidth {
				t.Errorf("output width = %d, want %d", out.Bounds().Dx(), targetWidth)
			}
			if out.Bounds().Dy() != expectedHeight {
				t.Errorf("output height = %d, want %d", out.Bounds().Dy(), expectedHeight)
			}
		})
	}
}

func BenchmarkResizeMethods(b *testing.B) {
	srcImg := generateTestCardImage(488, 680)
	const targetWidth = CardFullWidth

	b.Run("CatmullRom", func(b *testing.B) {
		for b.Loop() {
			_ = resizeToWidthWithInterpolator(srcImg, targetWidth, draw.CatmullRom)
		}
	})
	b.Run("BiLinear", func(b *testing.B) {
		for b.Loop() {
			_ = resizeToWidthWithInterpolator(srcImg, targetWidth, draw.BiLinear)
		}
	})
	b.Run("ApproxBiLinear", func(b *testing.B) {
		for b.Loop() {
			_ = resizeToWidthWithInterpolator(srcImg, targetWidth, draw.ApproxBiLinear)
		}
	})
	b.Run("NearestNeighbor", func(b *testing.B) {
		for b.Loop() {
			_ = resizeToWidthWithInterpolator(srcImg, targetWidth, draw.NearestNeighbor)
		}
	})
}

func generateTestCardImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8((x * 255) / w)
			g := uint8((y * 255) / h)
			b := uint8(((x + y) * 128) / (w + h))
			if (x+y)%16 < 4 {
				r = 255 - r
				g = 255 - g
				b = 255 - b
			}
			if x < 15 || x >= w-15 || y < 15 || y >= h-15 {
				r, g, b = 20, 20, 20
			}
			cx, cy := w/2, h/2
			dx, dy := x-cx, y-cy
			if dx*dx+dy*dy < 4000 {
				r, g, b = 240, 200, 50
			}
			img.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func TestCardImageRetriesWhileButtonHoldsImage(t *testing.T) {
	var requests atomic.Int32
	withCardImageTransport(t, func(*http.Request) (*http.Response, error) {
		if requests.Add(1) == 1 {
			return &http.Response{StatusCode: 503, Body: http.NoBody}, nil
		}
		return jpegHTTPResponse(t, color.RGBA{R: 255, A: 255}), nil
	})
	synctest.Test(t, func(t *testing.T) {
		ClearCardImageCache()
		defer ClearCardImageCache()
		art := Artwork{ID: "held", CardName: "Held", PngURL: "https://example.test/held"}
		held, err := art.CardImage(CardViewFull)
		if err != nil {
			t.Fatal(err)
		}
		if held.Bounds().Size() != image.Pt(CardFullWidth, CardFullHeight) {
			t.Errorf("placeholder size %v", held.Bounds())
		}
		synctest.Wait()
		UpdateCardImages()
		time.Sleep(cardImageRetryBase)
		UpdateCardImages()
		synctest.Wait()
		UpdateCardImages()
		got, ready := defaultCardImageCache.Get(art.ID)
		if !ready || got != held || requests.Load() != 2 {
			t.Fatalf("ready=%v shared=%v requests=%d", ready, held == got, requests.Load())
		}
	})
}

func TestArtworkCompletionRunsOnUpdate(t *testing.T) {
	withCardImageTransport(t, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
	})
	synctest.Test(t, func(t *testing.T) {
		ClearCardImageCache()
		defer ClearCardImageCache()
		art := Artwork{ID: "late", CardName: "Late", PngURL: "https://example.test/image"}
		EnqueueCardImages([]Artwork{art})
		synctest.Wait()
		if art.ImageLoaded() {
			t.Error("worker applied failure before the game update")
		}
		CacheCardImage(art.ID, solidCardImage(color.White))
		UpdateCardImages()
		if _, ok := defaultCardImageCache.Get(art.ID); !ok {
			t.Fatal("late failure removed directly supplied artwork")
		}
	})
}

func TestPreloadFailureDoesNotRetryWithoutDemand(t *testing.T) {
	var requests atomic.Int32
	withCardImageTransport(t, func(*http.Request) (*http.Response, error) {
		requests.Add(1)
		return &http.Response{StatusCode: http.StatusServiceUnavailable, Body: http.NoBody}, nil
	})
	synctest.Test(t, func(t *testing.T) {
		ClearCardImageCache()
		defer ClearCardImageCache()
		art := Artwork{ID: "unused", PngURL: "https://example.test/unused"}
		EnqueueCardImages([]Artwork{art})
		synctest.Wait()
		UpdateCardImages()
		time.Sleep(cardImageRetryMax)
		UpdateCardImages()
		synctest.Wait()
		if requests.Load() != 1 {
			t.Fatalf("requests=%d", requests.Load())
		}
	})
}

func TestSetCardImageRequestHeaders(t *testing.T) {
	nativeReq, err := http.NewRequest(http.MethodGet, "https://cards.scryfall.io/test.jpg", nil)
	if err != nil {
		t.Fatal(err)
	}
	setCardImageRequestHeaders(nativeReq, "darwin")
	if got := nativeReq.Header.Get("User-Agent"); got != cardImageUserAgent {
		t.Fatalf("native User-Agent = %q, want %q", got, cardImageUserAgent)
	}
	if got := nativeReq.Header.Get("Accept"); got != "image/*" {
		t.Fatalf("native Accept = %q, want %q", got, "image/*")
	}

	jsReq, err := http.NewRequest(http.MethodGet, "https://cards.scryfall.io/test.jpg", nil)
	if err != nil {
		t.Fatal(err)
	}
	setCardImageRequestHeaders(jsReq, "js")
	if got := jsReq.Header.Get("User-Agent"); got != "" {
		t.Fatalf("js User-Agent = %q, want empty", got)
	}
	if got := jsReq.Header.Get("Accept"); got != "image/*" {
		t.Fatalf("js Accept = %q, want %q", got, "image/*")
	}
}

func TestLargePreviewDuringPreload(t *testing.T) {
	for _, timing := range []string{"fetching", "completed"} {
		t.Run(timing, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				cache := NewCardImageCache()
				g := cache.active.Load()
				defer g.cancel()
				art := Artwork{ID: "late-preview"}
				src := generateTestCardImage(CardLargeWidth, CardLargeHeight)
				resume := make(chan struct{})
				g.sources = cardImageIndex{art.ID: {func() (image.Image, error) {
					<-resume
					return src, nil
				}}}
				cache.Enqueue(art)
				synctest.Wait()
				if timing == "completed" {
					close(resume)
					synctest.Wait()
				}
				held, err := g.view(art, CardViewLarge)
				if err != nil {
					t.Fatal(err)
				}
				if timing == "fetching" {
					close(resume)
					synctest.Wait()
				}
				cache.Update()
				entry := g.entries[art.ID]
				if entry.pending == nil || entry.views[CardViewLarge].ready {
					t.Fatal("normal preload did not schedule a higher-resolution preview")
				}
				if _, ok := cache.Get(art.ID); !ok {
					t.Fatal("normal artwork unavailable during preview upgrade")
				}
				synctest.Wait()
				if len(g.completed) != 1 {
					t.Fatalf("expected one follow-up, got %d", len(g.completed))
				}
				result := <-g.completed
				if result.large == nil || result.large.Bounds() != src.Bounds() {
					t.Fatal("follow-up did not produce high-resolution artwork")
				}
				g.completed <- result
				cache.Update()
				got, err := g.view(art, CardViewLarge)
				if err != nil || got != held || !entry.views[CardViewLarge].ready || entry.pending != nil {
					t.Fatal("preview was not upgraded in place")
				}
			})
		})
	}
}

//go:build !js

package domain

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"io"
	"io/fs"
	"net/http"
	"testing"

	"github.com/benprew/s30/internal/artworkstore"
)

func persistentTestCache(t *testing.T, root string) (*CardImageCache, artworkstore.Store) {
	t.Helper()
	store, err := artworkstore.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	cache := NewCardImageCache()
	cache.store.Store(&store)
	t.Cleanup(cache.Clear)
	return cache, store
}

func TestArtworkPersistentCacheSurvivesClearAndReopen(t *testing.T) {
	root := t.TempDir()
	cache, store := persistentTestCache(t, root)
	art := Artwork{ID: "printing", BorderCropURL: "https://example.test/border-crop", PngURL: "https://example.test/png"}
	data := makeCardPNG(t, 32, 64, color.RGBA{R: 200, A: 255})
	requests := 0
	withCacheTransport(t, cache, func(req *http.Request) (*http.Response, error) {
		requests++
		if req.URL.String() != art.BorderCropURL {
			t.Errorf("unexpected request: %s", req.URL)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
	fetch := func(c *CardImageCache, art Artwork) {
		t.Helper()
		result := c.active.Load().fetch(&artworkRequest{art: art})
		if result.err != nil || result.img.Bounds().Size() != image.Pt(CardFullWidth, CardFullHeight) {
			t.Fatalf("fetch result: %v", result.err)
		}
	}
	fetch(cache, art)
	got, err := store.Get(art.BorderCropURL)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("persistent store should contain original bytes: %v", err)
	}
	if _, err := store.Get(art.PngURL); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unexpected cache entry for unused PNG URL: %v", err)
	}
	cache.Clear()
	fetch(cache, art)
	if requests != 1 {
		t.Fatalf("requests after Clear = %d, want 1", requests)
	}

	reopened, _ := persistentTestCache(t, root)
	withCacheTransport(t, reopened, func(*http.Request) (*http.Response, error) {
		t.Error("unexpected download after reopening persistent store")
		return nil, errors.New("offline")
	})
	fetch(reopened, art)
	fetch(reopened, Artwork{ID: "another-printing", PngURL: art.BorderCropURL})
}

func TestArtworkPersistentCacheRepairsCorruption(t *testing.T) {
	cache, store := persistentTestCache(t, t.TempDir())
	art := Artwork{ID: "printing", PngURL: "https://example.test/corrupt"}
	if err := store.Put(art.PngURL, []byte("invalid")); err != nil {
		t.Fatal(err)
	}
	data := makeCardPNG(t, 32, 64, color.RGBA{B: 200, A: 255})
	withCacheTransport(t, cache, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(data))}, nil
	})
	if _, err := cache.active.Load().download(art); err != nil {
		t.Fatal(err)
	}
	got, err := store.Get(art.PngURL)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("corrupt entry wasn't replaced: %v", err)
	}
}

func TestArtworkPersistentCacheKeepsSourcePrecedence(t *testing.T) {
	cache, store := persistentTestCache(t, t.TempDir())
	art := Artwork{ID: "printing", PngURL: "https://example.test/art"}
	remote := makeCardPNG(t, 32, 64, color.RGBA{R: 255, A: 255})
	if err := store.Put(art.PngURL, remote); err != nil {
		t.Fatal(err)
	}
	g := cache.active.Load()
	g.sources = cardImageIndex{
		art.ID: {func() (image.Image, error) {
			return solidCardImage(color.RGBA{G: 255, A: 255}), nil
		}},
	}
	withCacheTransport(t, cache, func(*http.Request) (*http.Response, error) {
		t.Error("unexpected download for locally supplied artwork")
		return nil, errors.New("offline")
	})
	result := g.fetch(&artworkRequest{art: art})
	if result.err != nil {
		t.Fatal(result.err)
	}
	if got := result.img.RGBAAt(0, 0); got.G != 255 || got.R != 0 {
		t.Fatalf("local artwork did not override cached download: %v", got)
	}
	got, err := store.Get(art.PngURL)
	if err != nil || !bytes.Equal(got, remote) {
		t.Fatalf("local artwork modified the persistent cache: %v", err)
	}
}

type unavailableArtworkStore struct{}

func (unavailableArtworkStore) Get(string) ([]byte, error) { return nil, fs.ErrPermission }
func (unavailableArtworkStore) Put(string, []byte) error   { return fs.ErrPermission }

func TestArtworkPersistentCacheFailureStillDownloads(t *testing.T) {
	cache := NewCardImageCache()
	var store artworkstore.Store = unavailableArtworkStore{}
	cache.store.Store(&store)
	withCacheTransport(t, cache, func(*http.Request) (*http.Response, error) {
		return jpegHTTPResponse(t, color.RGBA{R: 255, A: 255}), nil
	})
	art := Artwork{ID: "printing", PngURL: "https://example.test/art"}
	if _, err := cache.active.Load().download(art); err != nil {
		t.Fatal(err)
	}
}

func TestArtworkDownloadSizeLimit(t *testing.T) {
	cache, store := persistentTestCache(t, t.TempDir())
	art := Artwork{ID: "printing", BorderCropURL: "https://example.test/art"}
	data := make([]byte, artworkstore.MaxImageBytes+100)
	copy(data, makeCardPNG(t, 32, 64, color.RGBA{A: 255}))
	var body *bytes.Reader
	var length int64
	withCacheTransport(t, cache, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body), ContentLength: length}, nil
	})
	for _, size := range []int64{int64(len(data)), -1} {
		length = size
		body = bytes.NewReader(data)
		if _, err := cache.active.Load().download(art); !errors.Is(err, errArtworkUnavailable) {
			t.Fatalf("oversized download (Content-Length %d): %v", size, err)
		}
		if n := len(data) - body.Len(); n > artworkstore.MaxImageBytes+1 || (size > 0 && n != 0) {
			t.Fatalf("read %d bytes with Content-Length %d", n, size)
		}
		if _, err := store.Get(art.BorderCropURL); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("oversized response cached: %v", err)
		}
	}
	length = artworkstore.MaxImageBytes
	body = bytes.NewReader(data[:length])
	if _, err := cache.active.Load().download(art); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Get(art.BorderCropURL); err != nil || !bytes.Equal(got, data[:length]) {
		t.Fatalf("download at limit: %d bytes, %v", len(got), err)
	}
}

func TestArtworkPersistentCacheDoesNotStoreFailedDownloads(t *testing.T) {
	cache, store := persistentTestCache(t, t.TempDir())
	art := Artwork{ID: "printing", PngURL: "https://example.test/art"}
	for _, status := range []int{http.StatusNotFound, http.StatusServiceUnavailable, http.StatusOK} {
		withCacheTransport(t, cache, func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader([]byte("invalid image")))}, nil
		})
		if _, err := cache.active.Load().download(art); err == nil {
			t.Fatalf("expected failed download for status %d", status)
		}
		if _, err := store.Get(art.PngURL); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("should not cache status %d: %v", status, err)
		}
	}
}

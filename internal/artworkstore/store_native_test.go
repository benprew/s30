//go:build !js

package artworkstore

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestFileStoreImageLimit(t *testing.T) {
	store := fileStore{dir: t.TempDir()}
	const url = "https://example.test/card.jpg"
	data := make([]byte, MaxImageBytes+1)
	if err := store.Put(url, data[:MaxImageBytes]); err != nil {
		t.Fatal(err)
	}
	if err := store.Put(url, data); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized Put: %v", err)
	}
	if got, err := store.Get(url); err != nil || len(got) != MaxImageBytes {
		t.Fatalf("Get at limit: %d bytes, %v", len(got), err)
	}
	if err := os.WriteFile(store.path(url), data, 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Get(url); !errors.Is(err, ErrTooLarge) || got != nil {
		t.Fatalf("oversized Get: %d bytes, %v", len(got), err)
	}
}

func TestFileStorePersistsOriginalBytes(t *testing.T) {
	root := t.TempDir()
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	const url = "https://example.test/my/image.png?version=1"
	if _, getErr := store.Get(url); !errors.Is(getErr, fs.ErrNotExist) {
		t.Fatalf("missing Get: %v", getErr)
	}
	data := []byte{0xff, 0x00, 0x42}
	if putErr := store.Put(url, data); putErr != nil {
		t.Fatal(putErr)
	}
	reopened, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Get(url)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("Get = %v, %v; want %v", got, err, data)
	}
	if _, getErr := reopened.Get(url + "2"); !errors.Is(getErr, fs.ErrNotExist) {
		t.Fatalf("different URL Get: %v", getErr)
	}

	replacement := []byte("replacement")
	if putErr := reopened.Put(url, replacement); putErr != nil {
		t.Fatal(putErr)
	}
	got, err = store.Get(url)
	if err != nil || !bytes.Equal(got, replacement) {
		t.Fatalf("replacement Get = %v, %v", got, err)
	}

	entries, err := os.ReadDir(filepath.Join(root, "card-art-v1"))
	if err != nil || len(entries) != 1 || filepath.Ext(entries[0].Name()) != ".img" {
		t.Fatalf("expected one completed file and no temporary files, got %v, %v", entries, err)
	}
}

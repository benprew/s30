//go:build js

package artworkstore

import (
	"bytes"
	"errors"
	"io/fs"
	"strings"
	"syscall/js"
	"testing"
)

func TestBrowserStore(t *testing.T) {
	global := js.Global()
	original := global.Get("caches")
	t.Cleanup(func() { global.Set("caches", original) })
	global.Call("eval", `
		globalThis.caches = (() => {
			const caches = new Map();
			return {
				async open(name) {
					if (!caches.has(name)) caches.set(name, new Map());
					const entries = caches.get(name);
					return {
						async match(url) {
							if (url.endsWith("?oversized")) {
								return new Response(new ReadableStream({
									start(controller) {
										controller.enqueue(new Uint8Array(2 << 20));
										controller.enqueue(new Uint8Array(1));
									},
									async cancel() {
										throw new Error("cancel failed");
									}
								}));
							}
							return entries.get(url)?.clone();
						},
						async put(url, response) {
							if (url.includes("quota")) throw new Error("quota exceeded");
							entries.set(url, response);
						}
					};
				}
			};
		})();
	`)
	store, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	const url = "https://example.test/image.png"
	if _, getErr := store.Get(url); !errors.Is(getErr, fs.ErrNotExist) {
		t.Fatalf("missing Get: %v", getErr)
	}
	data := []byte{0xff, 0, 0x42}
	if putErr := store.Put(url, data); putErr != nil {
		t.Fatal(putErr)
	}
	reopened, err := Open("")
	if err != nil {
		t.Fatal(err)
	}
	got, err := reopened.Get(url)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("Get = %v, %v; want %v", got, err, data)
	}
	if putErr := store.Put(url+"?quota", data); putErr == nil || !strings.Contains(putErr.Error(), "quota exceeded") {
		t.Fatalf("Put should report promise rejection message, got %v", putErr)
	}
	if putErr := store.Put(url, make([]byte, MaxImageBytes+1)); !errors.Is(putErr, ErrTooLarge) {
		t.Fatalf("oversized Put: %v", putErr)
	}
	if got, err := store.Get(url + "?oversized"); !errors.Is(err, ErrTooLarge) || got != nil {
		t.Fatalf("oversized Get: %d bytes, %v", len(got), err)
	}
	global.Set("caches", js.Undefined())
	if _, getErr := store.Get(url); getErr == nil {
		t.Fatal("Get should report unavailable Cache API")
	}
}

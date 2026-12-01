package fonts

import (
	"testing"
	"testing/fstest"

	"github.com/benprew/s30/assets"
)

func TestReloadSuccessAndRollbackOnInvalidFont(t *testing.T) {
	t.Cleanup(func() {
		assets.Reset()
		if err := Reload(); err != nil {
			t.Fatalf("restore fonts failed: %v", err)
		}
	})

	origFont := MtgFont
	origSym := MtgSymFont

	if err := Reload(); err != nil {
		t.Fatalf("Reload vanilla fonts failed: %v", err)
	}
	if MtgFont == nil || MtgSymFont == nil {
		t.Fatal("reloaded fonts must not be nil")
	}

	reloadedFont := MtgFont
	reloadedSym := MtgSymFont
	if reloadedFont == origFont || reloadedSym == origSym {
		t.Fatal("expected Reload to construct fresh GoTextFaceSource instances")
	}

	badFS := fstest.MapFS{
		assets.PathMagicTTF: {Data: []byte("not-a-valid-ttf")},
	}
	assets.SetActiveFS(assets.NewLayeredFS(assets.Layer{FS: badFS}, assets.Layer{FS: assets.BaseFS()}))

	if err := Reload(); err == nil {
		t.Fatal("expected Reload to fail on invalid TTF bytes")
	}
	if MtgFont != reloadedFont || MtgSymFont != reloadedSym {
		t.Fatal("failed Reload must leave previous font sources untouched")
	}
}

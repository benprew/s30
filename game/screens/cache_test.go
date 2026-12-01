package screens

import "testing"

func TestClearImageCachesResetsCachedScreenImages(t *testing.T) {
	_ = getMenuSquareImage()
	_ = goldPlateImage()

	if menuSquareImage == nil {
		t.Fatal("expected menuSquareImage to be cached")
	}
	if goldPlateImg == nil {
		t.Fatal("expected goldPlateImg to be cached")
	}

	ClearImageCaches()

	if menuSquareImage != nil {
		t.Fatal("expected menuSquareImage to be nil after ClearImageCaches")
	}
	if goldPlateImg != nil || goldPlateLoaded {
		t.Fatal("expected goldPlate cache to be reset after ClearImageCaches")
	}

	// Re-populating after clear works cleanly.
	if getMenuSquareImage() == nil || goldPlateImage() == nil {
		t.Fatal("expected cached screen images to reload after ClearImageCaches")
	}
}

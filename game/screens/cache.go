package screens

// ClearImageCaches resets cached screen-level images so reloaded assets take
// effect.
func ClearImageCaches() {
	menuSquareImage = nil
	goldPlateMu.Lock()
	goldPlateImg = nil
	goldPlateLoaded = false
	goldPlateMu.Unlock()
}

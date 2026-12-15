//go:build !sparkle || !darwin || ios

package updates

func startSparkle() bool { return false }

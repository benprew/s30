//go:build sparkle && !ios

package updates

// #cgo LDFLAGS: -framework Cocoa -framework Sparkle
// void startSparkleUpdater(void);
import "C"

func startSparkle() bool {
	C.startSparkleUpdater()
	return true
}

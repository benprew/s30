package updates

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/benprew/s30/game/version"
)

const DefaultURL = "https://github.com/benprew/s30/releases/latest/download/s30-update-manifest.json"

type Release struct {
	Version     string
	DownloadURL string
	Platform    string
	pkg         *Package
}

// Check returns a newer release that has a signed download for the platform.
func Check(ctx context.Context, client *http.Client, endpoint, current, platform string) (*Release, error) {
	if !version.Valid(current) || PublicKey == "" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	client = artifactClient(client)
	data, err := readMetadata(ctx, client, endpoint, 64<<10)
	if err != nil {
		return nil, err
	}
	signature, err := readMetadata(ctx, client, endpoint+".sig", 256)
	if err != nil {
		return nil, err
	}
	manifest, err := VerifyManifest(data, strings.TrimSpace(string(signature)), PublicKey)
	if err != nil {
		return nil, err
	}
	pkg, ok := manifest.Platforms[platform]
	if !ok || !version.Newer(manifest.Version, current) {
		return nil, nil
	}
	if platform == "android" && pkg.VersionCode <= androidVersionCode() {
		return nil, nil
	}
	return &Release{Version: manifest.Version, Platform: platform, DownloadURL: pkg.URL, pkg: &pkg}, nil
}

func readMetadata(ctx context.Context, client *http.Client, endpoint string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/octet-stream")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("update metadata returned %d", res.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || int64(len(data)) > limit {
		return nil, fmt.Errorf("invalid update metadata size")
	}
	return data, nil
}

// Start checks once in the background. Unsupported platforms do not check.
func Start() <-chan *Release {
	result := make(chan *Release, 1)
	go func() {
		defer close(result)
		cleanupCompletedUpdates()
		androidUpdate.RLock()
		cacheDir, versionCode := androidUpdate.dir, androidUpdate.versionCode
		androidUpdate.RUnlock()
		cleanupAndroidUpdates(cacheDir, versionCode)
		if startSparkle() || !Supported() {
			return
		}
		endpoint := os.Getenv("S30_UPDATE_URL")
		if endpoint == "" {
			endpoint = DefaultURL
		}
		platform := runtime.GOOS + "/" + runtime.GOARCH
		if runtime.GOOS == "android" {
			platform = "android"
		}
		release, err := Check(context.Background(), http.DefaultClient, endpoint, version.Current, platform)
		if err == nil && release != nil {
			result <- release
		}
	}()
	return result
}

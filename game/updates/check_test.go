package updates

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

func checkClient(t *testing.T, manifest, signature string) *http.Client {
	t.Helper()
	const url = "https://github.com/benprew/s30/releases/latest/download/s30-update-manifest.json"
	return &http.Client{Transport: updateTransport(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.Header.Get("S30-Update-Protocol") != "" {
			t.Errorf("unexpected request: %s %v", req.Method, req.Header)
		}
		var body string
		switch req.URL.String() {
		case url:
			body = manifest
		case url + ".sig":
			body = signature
		default:
			t.Fatalf("unexpected URL %s", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
}

func TestCheckDirectRelease(t *testing.T) {
	oldKey := PublicKey
	t.Cleanup(func() { PublicKey = oldKey })
	for _, platform := range []string{"windows/amd64", "linux/arm64", "darwin/arm64", "android"} {
		t.Run(platform, func(t *testing.T) {
			r, key := signedRelease(t, platform, []byte("game"))
			PublicKey = key
			client := checkClient(t, string(r.Manifest), r.Signature+"\n")
			for _, current := range []string{"v1.9.0", "2.0.0-rc.1", "2.0.0", "v2.1.0"} {
				got, err := Check(context.Background(), client, DefaultURL, current, platform)
				if err != nil {
					t.Fatal(err)
				}
				if current == "2.0.0" || current == "v2.1.0" {
					if got != nil {
						t.Fatalf("unexpected update from %s", current)
					}
					continue
				}
				if got == nil || got.Version != r.Version || got.DownloadURL != testArtifact("s30", []byte("game")).URL || got.Platform != platform || got.CanInstall() != (platform != "darwin/arm64") {
					t.Fatalf("signed check = %+v", got)
				}
			}
			if got, err := Check(context.Background(), client, DefaultURL, "v1.0.0", "unsupported"); err != nil || got != nil {
				t.Fatalf("missing platform = %+v, %v", got, err)
			}
		})
	}
}

func TestCheckRejectsInvalidMetadata(t *testing.T) {
	r, key := signedRelease(t, "windows/amd64", []byte("game"))
	oldKey := PublicKey
	PublicKey = key
	t.Cleanup(func() { PublicKey = oldKey })
	for _, tc := range []struct{ name, manifest, signature string }{
		{"changed manifest", string(r.Manifest) + " ", r.Signature},
		{"missing signature", string(r.Manifest), ""},
		{"large signature", string(r.Manifest), r.Signature + strings.Repeat(" ", 257)},
		{"large manifest", strings.Repeat(" ", 65537), r.Signature},
		{"invalid JSON", "{", r.Signature},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Check(context.Background(), checkClient(t, tc.manifest, tc.signature), DefaultURL, "v1.0.0", "windows/amd64")
			if err == nil || got != nil {
				t.Fatalf("invalid release = %+v, %v", got, err)
			}
		})
	}
}

func TestCheckRejectsFailedRequest(t *testing.T) {
	oldKey := PublicKey
	t.Cleanup(func() { PublicKey = oldKey })
	r, key := signedRelease(t, "linux/amd64", []byte("game"))
	PublicKey = key
	for _, status := range []int{404, 502} {
		client := &http.Client{Transport: updateTransport(func(req *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(string(r.Manifest)))}, nil
		})}
		if got, err := Check(context.Background(), client, DefaultURL, "v1.0.0", "linux/amd64"); err == nil || got != nil {
			t.Fatal("accepted failed response")
		}
	}
}

func TestAndroidVersionCodeMustIncrease(t *testing.T) {
	r, key := signedRelease(t, "android", []byte("apk"))
	oldKey := PublicKey
	PublicKey = key
	ConfigureAndroid("", 42, nil)
	t.Cleanup(func() { PublicKey = oldKey; ConfigureAndroid("", 0, nil) })
	client := checkClient(t, string(r.Manifest), r.Signature)
	if got, _ := Check(context.Background(), client, DefaultURL, "v1.0.0", "android"); got != nil {
		t.Fatal("same Android version code was accepted")
	}
	ConfigureAndroid("", 41, nil)
	if got, err := Check(context.Background(), client, DefaultURL, "v1.0.0", "android"); err != nil || got == nil {
		t.Fatalf("signed Android release = %+v, %v", got, err)
	}
}

func TestDevelopmentBuildDoesNotCheck(t *testing.T) {
	oldKey := PublicKey
	t.Cleanup(func() { PublicKey = oldKey })
	PublicKey = ""
	if got, err := Check(context.Background(), nil, "invalid", "1.0.0", "linux/amd64"); got != nil || err != nil {
		t.Fatalf("check without a pinned key = %+v, %v", got, err)
	}
	PublicKey = "test"
	for _, current := range []string{"dev", "v1.2.3-dirty", "v1.2.3-2-gabcd123", "v1.2.3-2-gabcd123-dirty"} {
		got, err := Check(context.Background(), nil, "invalid", current, "darwin/arm64")
		if got != nil || err != nil {
			t.Fatalf("Check(%q) = %+v, %v", current, got, err)
		}
	}
}

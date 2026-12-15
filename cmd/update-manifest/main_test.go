package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/benprew/s30/game/updates"
)

func TestSignReleaseBindsBuildArtifacts(t *testing.T) {
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key := base64.StdEncoding.EncodeToString(public)
	t.Setenv("UPDATE_SIGNING_KEY", base64.StdEncoding.EncodeToString(private.Seed()))
	t.Setenv("UPDATE_PUBLIC_KEY", key)
	root := t.TempDir()
	macDir := filepath.Join(root, "s30_mac.dmg")
	if err = os.Mkdir(macDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(macDir, "s30_mac.dmg"), []byte("universal"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, entry := range releaseFiles {
		dir := filepath.Join(root, entry.game)
		if err = os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, entry.game), []byte(entry.game), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err = os.WriteFile(filepath.Join(root, "s30_android.apk", "s30_android.version"), []byte("1002003"), 0600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "manifest.json")
	if err = signRelease("v1.2.3", root, output); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := os.ReadFile(output + ".sig")
	if err != nil {
		t.Fatal(err)
	}
	manifest, err := updates.VerifyManifest(data, strings.TrimSpace(string(sig)), key)
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Platforms) != 7 || manifest.Platforms["android"].VersionCode != 1002003 {
		t.Fatalf("manifest = %+v", manifest)
	}
	mac := manifest.Platforms["darwin/arm64"]
	if mac != manifest.Platforms["darwin/amd64"] || !strings.HasSuffix(mac.URL, "/s30_mac.dmg") {
		t.Fatalf("expected one universal Mac disk image, got %+v", mac)
	}
	if strings.Contains(string(data), `"helper"`) {
		t.Fatal("manifest contains an external updater")
	}
	for _, entry := range releaseFiles {
		if !strings.HasSuffix(manifest.Platforms[entry.platform].URL, "/"+entry.game) {
			t.Fatalf("incorrect URL for %s", entry.platform)
		}
	}
	t.Setenv("UPDATE_PUBLIC_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err = signRelease("v1.2.3", root, filepath.Join(root, "bad.json")); err == nil {
		t.Fatal("mismatched signing key was accepted")
	}
}

func TestPublicReleaseFiles(t *testing.T) {
	workflow, err := os.ReadFile("../../.github/workflows/release.yml")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(workflow), "s30-updater") {
		t.Fatal("workflow still builds a separate updater")
	}
	_, publish, ok := strings.Cut(string(workflow), "gh release create")
	if !ok {
		t.Fatal("missing GitHub release command")
	}
	for _, file := range []string{"s30_mac.dmg", "s30_windows.exe", "s30_windows-arm.exe", "s30_linux", "s30_linux-arm", "s30_android.apk", "s30_ios.ipa"} {
		if !strings.Contains(publish, "artifacts/"+file+"/"+file) {
			t.Errorf("missing release download %s", file)
		}
	}
	for _, file := range []string{"artifacts/s30_mac.dmg/appcast.xml", "s30-update-manifest.json", "s30-update-manifest.json.sig"} {
		if !strings.Contains(publish, file) {
			t.Errorf("missing release metadata %s", file)
		}
	}
	for _, internal := range []string{"s30_mac.zip", "s30-updater_", ".idsig", ".aab", ".xcarchive", "s30_mac-intel", "s30_mac-apple-silicon"} {
		if strings.Contains(publish, internal) {
			t.Errorf("unexpected release download %s", internal)
		}
	}
}

func TestGitHubUpdateURLs(t *testing.T) {
	const base = "https://github.com/benprew/s30/releases/latest/download/"
	if updates.DefaultURL != base+"s30-update-manifest.json" {
		t.Errorf("manifest URL = %s", updates.DefaultURL)
	}
	plist, err := os.ReadFile("../../macos/Info.plist")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(plist), "<string>"+base+"appcast.xml</string>") {
		t.Error("Sparkle must read the appcast from GitHub")
	}
}

func TestVerifyKeyPair(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	seed := base64.StdEncoding.EncodeToString(priv.Seed())
	key := base64.StdEncoding.EncodeToString(pub)
	if _, got, verifyErr := verifyKeyPair(seed+"\n", " "+key+"\n"); verifyErr != nil || got != key {
		t.Fatalf("verifyKeyPair = %q, %v", got, verifyErr)
	}
	for _, tc := range []struct{ name, seed, key string }{
		{"mismatched key", seed, base64.StdEncoding.EncodeToString(make([]byte, ed25519.PublicKeySize))},
		{"short seed", base64.StdEncoding.EncodeToString([]byte("short")), key},
		{"invalid base64", "!!!", key},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, verifyErr := verifyKeyPair(tc.seed, tc.key); verifyErr == nil {
				t.Fatal("invalid key pair was accepted")
			}
		})
	}
}

func TestMacReleaseScripts(t *testing.T) {
	buildScript, err := os.ReadFile("../../macos/build.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"-verify-key",
		`local-name()="bundleIdentifier"`,
		"com.throwingbones.s30",
		"MAC_NOTARY_KEYCHAIN",
	} {
		if !strings.Contains(string(buildScript), want) {
			t.Errorf("macos/build.sh missing %q", want)
		}
	}

	signingScript, err := os.ReadFile("../../macos/signing.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"umask 077",
		`--keychain "$keychain"`,
		"MAC_NOTARY_KEYCHAIN=",
	} {
		if !strings.Contains(string(signingScript), want) {
			t.Errorf("macos/signing.sh missing %q", want)
		}
	}

	sparkleObjC, err := os.ReadFile("../../game/updates/sparkle_darwin.m")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(sparkleObjC), "NSApp.mainMenu.numberOfItems") {
		t.Error("sparkle_darwin.m must check mainMenu item count before indexing")
	}
}

#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
: "${VERSION:?Set VERSION to the stable release tag}"
: "${SPARKLE_PUBLIC_KEY:?Set the Sparkle public key}"
: "${SPARKLE_PRIVATE_KEY:?Set the Sparkle private key}"
SPARKLE_PUBLIC_KEY=$(printf '%s' "$SPARKLE_PUBLIC_KEY" | tr -d '[:space:]')
SPARKLE_PRIVATE_KEY=$(printf '%s' "$SPARKLE_PRIVATE_KEY" | tr -d '[:space:]')
printf '%s\n' "$SPARKLE_PRIVATE_KEY" | go run ./cmd/update-manifest -verify-key "$SPARKLE_PUBLIC_KEY"
go run ./cmd/update-manifest -android-version-code -version "$VERSION" >/dev/null

mkdir -p dist
stage=$(mktemp -d "${TMPDIR:-/tmp}/s30-build.XXXXXXXX")
trap 'rm -rf "$stage"' EXIT
sparkle="$stage/sparkle"
mkdir -p "$sparkle" "$stage/feed"
archive=dist/Sparkle-2.11.0.tar.xz
if [[ ! -f "$archive" ]]; then
    curl -fLsS --retry 3 -o "$stage/sparkle.tar.xz" \
        https://github.com/sparkle-project/Sparkle/releases/download/2.11.0/Sparkle-2.11.0.tar.xz
    mv "$stage/sparkle.tar.xz" "$archive"
fi
echo "34940e60a4f8a0b1c3bcbb8a6ecc15a0708b55d0b667e9a3bfc732df354bb89e  $archive" | shasum -a 256 -c -
tar -xf "$archive" -C "$sparkle" ./Sparkle.framework ./bin ./LICENSE

image="$stage/image"
app="$image/S30.app"
dmg="$stage/feed/s30_mac.dmg"
contents="$app/Contents"
mkdir -p "$contents/MacOS" "$contents/Frameworks" "$contents/Resources"
cp macos/Info.plist "$contents/"
plutil -insert CFBundleVersion -string "${VERSION#v}" "$contents/Info.plist"
plutil -insert CFBundleShortVersionString -string "${VERSION#v}" "$contents/Info.plist"
plutil -insert SUPublicEDKey -string "$SPARKLE_PUBLIC_KEY" "$contents/Info.plist"
plutil -lint "$contents/Info.plist"
ditto "$sparkle/Sparkle.framework" "$contents/Frameworks/Sparkle.framework"
cp "$sparkle/LICENSE" "$contents/Resources/Sparkle-LICENSE"
icons="$stage/S30.iconset"
mkdir "$icons"
for size in 16 32 128 256 512; do
    sips -z "$size" "$size" -s format png assets/art/app-icon.jpeg --out "$icons/icon_${size}x${size}.png" >/dev/null
    sips -z "$((size*2))" "$((size*2))" -s format png assets/art/app-icon.jpeg --out "$icons/icon_${size}x${size}@2x.png" >/dev/null
done
iconutil -c icns "$icons" -o "$contents/Resources/S30.icns"

export MACOSX_DEPLOYMENT_TARGET=13.0 CGO_ENABLED=1 GOOS=darwin
export CGO_CFLAGS="-F$sparkle"
export CGO_LDFLAGS="-F$sparkle"
for arch in arm64 amd64; do
    GOARCH="$arch" go build -trimpath -tags sparkle \
        -ldflags "-extldflags=-Wl,-rpath,@executable_path/../Frameworks -X github.com/benprew/s30/game/version.Current=$VERSION" \
        -o "$stage/$arch" .
done
lipo -create "$stage/arm64" "$stage/amd64" -output "$contents/MacOS/s30"
architectures=$(lipo -archs "$contents/MacOS/s30")
[[ "$architectures" == "x86_64 arm64" || "$architectures" == "arm64 x86_64" ]]

if [[ -n "${MAC_SIGN_IDENTITY:-}" ]]; then
    framework="$contents/Frameworks/Sparkle.framework"
    nested="$framework/Versions/B"
    for service in "$nested"/XPCServices/*.xpc; do
        codesign --force --options runtime --timestamp --preserve-metadata=entitlements --sign "$MAC_SIGN_IDENTITY" "$service"
    done
    for item in "$nested/Autoupdate" "$nested/Updater.app" "$framework" "$app"; do
        codesign --force --options runtime --timestamp --sign "$MAC_SIGN_IDENTITY" "$item"
    done
else
    codesign --force --sign - "$app"
fi
codesign --verify --deep --strict "$app"
ln -s /Applications "$image/Applications"
hdiutil create -volname "Shandalar 30" -srcfolder "$image" -fs HFS+ -format UDZO "$dmg"

if [[ -n "${MAC_SIGN_IDENTITY:-}" ]]; then
    codesign --timestamp --sign "$MAC_SIGN_IDENTITY" "$dmg"
    notary_args=(--keychain-profile s30-notary --wait)
    if [[ -n "${MAC_NOTARY_KEYCHAIN:-}" ]]; then
        notary_args+=(--keychain "$MAC_NOTARY_KEYCHAIN")
    fi
    xcrun notarytool submit "$dmg" "${notary_args[@]}"
    xcrun stapler staple "$dmg"
    xcrun stapler validate "$dmg"
    codesign --verify --strict "$dmg"
    spctl --assess --type open --context context:primary-signature "$dmg"
fi

printf '%s\n' "$SPARKLE_PRIVATE_KEY" | "$sparkle/bin/generate_appcast" --ed-key-file - \
    --download-url-prefix "https://github.com/benprew/s30/releases/download/$VERSION/" "$stage/feed"
feed="$stage/feed/appcast.xml"
printf '%s\n' "$SPARKLE_PRIVATE_KEY" | "$sparkle/bin/sign_update" --ed-key-file - --verify "$feed"
bundle_id=$(xmllint --xpath 'string(/rss/channel/*[local-name()="bundleIdentifier"])' "$feed")
[[ "$bundle_id" == "com.throwingbones.s30" ]]
signature=$(xmllint --xpath 'string(/rss/channel/item/enclosure/@*[local-name()="edSignature"])' "$feed")
test -n "$signature"
url=$(xmllint --xpath 'string(/rss/channel/item/enclosure/@url)' "$feed")
[[ "$url" == "https://github.com/benprew/s30/releases/download/$VERSION/s30_mac.dmg" ]]
printf '%s\n' "$SPARKLE_PRIVATE_KEY" | "$sparkle/bin/sign_update" --ed-key-file - --verify "$dmg" "$signature"
mv "$dmg" "$feed" dist/

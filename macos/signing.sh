#!/usr/bin/env bash
set -euo pipefail

if [[ -z "${MAC_CERTIFICATE:-}${MAC_CERTIFICATE_PASSWORD:-}${MAC_APPLE_ID:-}${MAC_TEAM_ID:-}${MAC_APP_PASSWORD:-}" ]]; then
    echo "::warning::Using an ad hoc signature. Gatekeeper can require manual approval."
    exit 0
fi

: "${MAC_CERTIFICATE:?Set the base64 Developer ID Application certificate and key}"
: "${MAC_CERTIFICATE_PASSWORD:?Set the PKCS12 password}"
: "${MAC_APPLE_ID:?Set the Apple ID}"
: "${MAC_TEAM_ID:?Set the developer team ID}"
: "${MAC_APP_PASSWORD:?Set the app-specific password}"

umask 077
keychain="$RUNNER_TEMP/s30.keychain-db"
password=$(openssl rand -hex 32)
certificate="$RUNNER_TEMP/s30.p12"
trap 'rm -f "$certificate"' EXIT
printf '%s' "$MAC_CERTIFICATE" | base64 -D > "$certificate"
security create-keychain -p "$password" "$keychain"
security set-keychain-settings -lut 21600 "$keychain"
security unlock-keychain -p "$password" "$keychain"
security import "$certificate" -k "$keychain" -P "$MAC_CERTIFICATE_PASSWORD" -T /usr/bin/codesign
security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$password" "$keychain" >/dev/null
security list-keychains -d user -s "$keychain" "$HOME/Library/Keychains/login.keychain-db"
identity=$(security find-identity -v -p codesigning "$keychain" | awk '/Developer ID Application:/ {print $2}')
[[ "$identity" =~ ^[[:xdigit:]]{40}$ ]] || { echo "Expected one Developer ID Application identity" >&2; exit 1; }
echo "MAC_SIGN_IDENTITY=$identity" >> "$GITHUB_ENV"
echo "MAC_NOTARY_KEYCHAIN=$keychain" >> "$GITHUB_ENV"
xcrun notarytool store-credentials s30-notary \
    --keychain "$keychain" \
    --apple-id "$MAC_APPLE_ID" --team-id "$MAC_TEAM_ID" --password "$MAC_APP_PASSWORD"

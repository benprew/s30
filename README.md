# Shandalar 30th Anniversary Edition

A modern, open-source reimagining of MicroProse's 1997 *Magic: The Gathering* game
aka "Shandalar." Shandalar is a roguelike deck-building adventure: you wander an
isometric overworld, visit cities to trade and build your deck, hunt down rival
wizards, collect the five colored amulets, and eventually take down the big bad of
Shandalar.

Written in Go using the [Ebiten](https://ebitengine.org) game engine, with a full MTG rules engine under the
hood.

> Note: this repo started as a solo hobby project and is still very much a
> work in progress. Expect rough edges. Bug reports and patches are very
> welcome — see [CONTRIBUTING.md](CONTRIBUTING.md).

## Features

- **Isometric overworld** with Perlin-noise terrain (water, sand, marsh,
  plains, forest, mountains, snow), chunked loading, and autotiling.
- **Cities** (hamlets, towns, capitals) with card shops, wisemen, and quests.
- **Rival wizards** wander the map with chase/wander AI; duel them, bribe
  them, or avoid them.
- **Full MTG duels** powered by a rules engine based on [mage-go](https://github.com/benprew/mage-go) (itself
  derived from XMage), with combat visuals, aura rendering, stack
  visualization, and targeting UI.
- **Modern MTG rules** — duels follow modern MTG Comprehensive Rules
  (post-M10, so classic mechanics like mana burn are absent, combat damage
  does not use the stack, and cards follow modern Oracle text).
- **Deck building** with drag-and-drop deck editor and a multi-deck
  collection.
- **AI opponents** — heuristic-based today, with a MinMax-with-search AI in
  progress.
- **Sound** (press <kbd>M</kbd> to mute).
- **Collectible alternate art** — each owned card keeps its artwork across
  decks, duels, trading, and saves. Add Scryfall artwork by set in the card
  data.
- **Cross-platform**: Linux, Windows (x64 + ARM), macOS (Intel + Apple
  Silicon), WebAssembly, and a WIP Android build.

## Play it

- **Web:** a WASM build is hosted at <https://throwingbones.com/ben/s30/>
  (no install required — just a browser that can handle a few MB of Go
  WebAssembly).
- **Windows, macOS, Linux, Android:** grab the latest build from the
  [GitHub releases page](https://github.com/benprew/s30/releases).

Want to build from source or hack on the game? See [CONTRIBUTING.md](CONTRIBUTING.md).

## Versions and updates

The title screen and bug reports show the game version. GitHub release builds use their release tag (for example, `v1.2.3`), including Android and iOS builds. Local `make` builds use `git describe --tags --always --dirty`. Use `make VERSION=v1.2.3` to set a version explicitly. Plain `go build` uses `dev`; to stamp it, add `-ldflags "-X github.com/benprew/s30/game/version.Current=v1.2.3"`.

On macOS 13 or later, open `s30_mac.dmg` and drag **S30.app** to the **Applications** shortcut. Eject the disk image and open **S30** from Applications. The same app runs on Intel and Apple Silicon. Sparkle 2 checks the [GitHub appcast](https://github.com/benprew/s30/releases/latest/download/appcast.xml) automatically, verifies the signed feed and disk image, and can install the update when the game quits. Use **S30 → Check for Updates…** to check immediately. Saves stay in `~/.s30/saves`.

Other supported release builds fetch the [update manifest](https://github.com/benprew/s30/releases/latest/download/s30-update-manifest.json) and its [signature](https://github.com/benprew/s30/releases/latest/download/s30-update-manifest.json.sig) from GitHub once when the title screen first updates. Windows and standalone Linux builds offer **Update and restart**. Android offers **Install update** and opens the system installer, where the player approves the update. Standalone Mac binaries open the browser for a one-time switch to the app. **Later** dismisses the notice for this session and cancels an active download. Failed checks do not interrupt play. Development builds, local builds with changes after a tag, iOS builds, and browser builds do not check for updates.

Windows, Linux and Android automatic updates require a manifest signed with Ed25519. The installed game contains the public key. Builds without this key skip the manifest check. Each signed entry binds the version, platform, download URL, SHA-256 checksum, and file size. Downloads go into a private directory and must pass verification before installation. Updates start from the title screen before a game is created or loaded. On Windows and Linux, S30 uses `go-selfupdate` to verify the SHA-256 again and replace the executable. It starts the new game with the original arguments and working directory. The old process exits only after the new process starts. If startup fails, S30 tries to restore the old executable. If recovery fails, the backup stays in `.s30-update-*/previous` beside the game. S30 cleans up completed updates and downloads abandoned for more than 48 hours on startup.

Linux updates require a writable standalone installation. Executables in system directories, AppImage, Flatpak, and Snap installations use their distribution's update method. Package maintainers can set `S30_DISABLE_AUTO_UPDATE=1`. Windows installations also need a writable game directory; the updater does not request administrator access. Android requires permission to install apps from S30 and an APK with the same application ID and a compatible signing certificate. See [Android releases](mobile/android/README.md).

Before publishing the first release with automatic updates:

1. Create the signing key outside the repository: `go run ./cmd/update-manifest -keygen -out /secure/path/s30-update`. Keep the `.key` file private and backed up. The `.pub` file contains the public key.
2. Set the GitHub Actions secret `UPDATE_SIGNING_KEY` to the `.key` file's base64 seed. Set the repository variable `UPDATE_PUBLIC_KEY` to the `.pub` file's base64 public key, without a trailing newline. These keys are separate from the Android APK signing key. Keep both signing identities for future releases.
3. Generate a separate Sparkle Ed25519 key with `go run ./cmd/update-manifest -keygen -out /secure/path/s30-sparkle`. Set the variable `SPARKLE_PUBLIC_KEY` from the .pub file and the secret `SPARKLE_PRIVATE_KEY` from the .key file. Keep the private seed backed up across releases.
4. For Developer ID signing and notarization, set the secrets `MAC_CERTIFICATE` (base64 PKCS#12 containing the Developer ID Application certificate and private key), `MAC_CERTIFICATE_PASSWORD`, `MAC_APPLE_ID`, `MAC_TEAM_ID` and `MAC_APP_PASSWORD` (app-specific password). Leaving all five unset produces an ad hoc build that can require Gatekeeper approval. An incomplete configuration stops the release.

On a Mac with Xcode, export both Sparkle variables and run `make macapp VERSION=v1.2.3` to create `dist/s30_mac.dmg` and `dist/appcast.xml`. For local notarization, set `MAC_SIGN_IDENTITY` to the Developer ID Application identity and configure an `s30-notary` profile with `xcrun notarytool store-credentials`. The release build signs the app and disk image with Developer ID when configured. It notarizes and staples the disk image before Sparkle signs it. The build verifies both Sparkle signatures. Use disposable keys for local tests.

The release job publishes the game downloads, signed manifest, signature and signed Sparkle feed on GitHub. The deprecated `s30-web` endpoints remain available for older clients. Local builds with a pinned key can use `make VERSION=v1.2.3 UPDATE_PUBLIC_KEY=<base64-public-key>`.

Set `S30_UPDATE_URL` to the full manifest URL during development. The game appends `.sig` to that URL for the signature. Game downloads must use `https://github.com/benprew/s30/releases/download/<version>/<file>`. The pinned signing key still applies.

## License

S30 is released under the **GNU General Public License v2** — see [LICENSE](LICENSE).

*Magic: The Gathering* is a trademark of Wizards of the Coast. This project is an
unaffiliated fan project for educational and non-commercial purposes. Card images
and data are not distributed with the source; you will need to provide your own.

# Contributing to Shandalar 30

## Run the game

Clone the repository with Git.

```sh
git clone https://github.com/benprew/s30.git
cd s30
```

The game needs Go 1.27.4 or newer.

| System | Setup |
| --- | --- |
| macOS or Windows | Install GNU Make and [Go](https://go.dev/dl/). |
| Debian or Ubuntu | Install GNU Make, then run `sudo apt-get update && make builddeps`. |
| Fedora | Install GNU Make, then run `make fedorabuilddeps`. |
| Nix on x86-64 Linux | Run `nix develop`. |

The Linux targets install Go if missing. If your distribution ships Go 1.20
or earlier, [install Go](https://go.dev/dl/) first.

Run `make run` to start the game.

## Submit a change

1. For larger changes, [open an issue](https://github.com/benprew/s30/issues) first. Small fixes can go straight to a pull request.
2. Run `make lint` and `make test` before pushing. Linting requires `modernize`, `golangci-lint`, and `uv`.
3. Open a pull request explaining what changed and why. Screenshots help with UI changes.

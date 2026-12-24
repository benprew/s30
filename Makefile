DIST_DIR := dist
VERSION ?= $(shell git describe --tags --always --dirty)
UPDATE_PUBLIC_KEY ?=
VERSION_FLAGS := -ldflags "-X github.com/benprew/s30/game/version.Current=$(VERSION) -X github.com/benprew/s30/game/updates.PublicKey=$(UPDATE_PUBLIC_KEY)"
GOROOT   = $(shell go env GOROOT)

MKDIR_DIST      := mkdir -p $(DIST_DIR)
COPY_WEB_ASSETS = cp "$(GOROOT)/lib/wasm/wasm_exec.js" index.html main.html manifest.webmanifest desktop/s30.png $(DIST_DIR)/
RM_DIST         := rm -rf $(DIST_DIR)
PYTHON          := python3

# OS detection: Windows sets OS=Windows_NT; macOS and Linux leave it unset.
# uname is only called on non-Windows so it is safe on all platforms.
ifeq ($(OS),Windows_NT)
# Windows — check whether the shell is cmd.exe or a POSIX shell (Git Bash / MSYS2).
	ifneq ($(filter cmd cmd.exe,$(notdir $(subst \,/,$(SHELL)))),)
		MKDIR_DIST       := if not exist $(DIST_DIR) mkdir $(DIST_DIR)
		COPY_WEB_ASSETS  := copy /y "$(subst /,\,$(GOROOT))\lib\wasm\wasm_exec.js" $(DIST_DIR)\ >nul && copy /y index.html $(DIST_DIR)\ >nul && copy /y main.html $(DIST_DIR)\ >nul && copy /y manifest.webmanifest $(DIST_DIR)\ >nul && copy /y desktop\s30.png $(DIST_DIR)\ >nul
		RM_DIST          := if exist $(DIST_DIR) rmdir /s /q $(DIST_DIR)
		PYTHON           := python
	endif
endif

.PHONY: default run pprof duelprofile test test-flaky test-gui icons winres build winbuild macbuild macapp webbuild webdeploy clean builddeps fedorabuilddeps osdeps fedoraosdeps pydeps lint test-duel-memory

default: build

icons:
	go run ./cmd/app-icons

winres: export GOOS = $(shell go env GOHOSTOS)
winres: export GOARCH = $(shell go env GOHOSTARCH)
winres:
	go generate desktop_icon.go

ifeq ($(OS),Windows_NT)
build run: winres
endif

run:
	go run $(VERSION_FLAGS) . -v mtg,duel

webrun: webbuild
	$(PYTHON) -m http.server -d $(DIST_DIR) 8080

pprof:
	go run $(VERSION_FLAGS) -tags pprof . -pprof 127.0.0.1:6060 -v mtg,duel

duelprofile:
	$(MKDIR_DIST)
	go build -trimpath -o $(DIST_DIR)/duel_profile ./cmd/duel_test

test:
	go test ./...

test-flaky:
	go test -count=20 -shuffle=on ./...

test-gui:
	go run ./cmd/gui_test

test-duel-memory:
	S30_DUEL_MEMORY_TEST=1 go test ./cmd/duel_test -run '^TestDuelMemoryRegression$$' -count=1 -v

build:
	$(MKDIR_DIST)
	go build -trimpath $(VERSION_FLAGS) -o $(DIST_DIR)/s30 .

winbuild: export GOOS=windows
winbuild: export GOARCH=amd64
winbuild: winres
	$(MKDIR_DIST)
	go build -trimpath $(VERSION_FLAGS) -o $(DIST_DIR)/s30.exe .

macapp:
	VERSION="$(VERSION)" bash macos/build.sh

macbuild: export MACOSX_DEPLOYMENT_TARGET=12.0
macbuild: export CGO_ENABLED=1
macbuild: export GOOS=darwin
macbuild: export GOARCH=arm64
macbuild:
	$(MKDIR_DIST)
	go build -trimpath $(VERSION_FLAGS) -o $(DIST_DIR)/s30_mac_arm .

# https://ebitengine.org/en/documents/webassembly.html
webbuild: export GOOS=js
webbuild: export GOARCH=wasm
webbuild:
	$(MKDIR_DIST)
	go build -trimpath $(VERSION_FLAGS) -o $(DIST_DIR)/s30.wasm .
	$(COPY_WEB_ASSETS)

webdeploy: webbuild
	scp $(DIST_DIR)/s30.wasm $(DIST_DIR)/wasm_exec.js $(DIST_DIR)/index.html $(DIST_DIR)/main.html $(DIST_DIR)/manifest.webmanifest $(DIST_DIR)/s30.png throwingbones@throwingbones:/var/www/html/throwingbones/ben/s30/

clean:
	$(RM_DIST)

# Ebitengine loads these libraries at run time.
APT_DEPS := libx11-6 libgl1 libglx-mesa0 libxcursor1 libxi6 libxinerama1 libxrandr2 libxrender1 libxext6
DNF_DEPS := libX11 libglvnd-glx mesa-libGL mesa-dri-drivers libXcursor libXi libXinerama libXrandr libXrender libXext alsa-lib

osdeps:
	sudo apt-get satisfy -y $(APT_DEPS) 'libasound2t64 | libasound2'

fedoraosdeps:
	sudo dnf install -y $(DNF_DEPS)

pydeps:
	uv sync

builddeps: APT_DEPS += git $(if $(shell command -v go),,golang-go)
builddeps: osdeps

fedorabuilddeps: DNF_DEPS += git $(if $(shell command -v go),,golang)
fedorabuilddeps: fedoraosdeps

builddeps fedorabuilddeps:
	go version

lint:
	modernize -fix ./...
	golangci-lint run --fix
	uv run ruff check --fix .
	uv run ruff format .
	uv run ty check .

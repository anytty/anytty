SHELL := /bin/bash
.SHELLFLAGS := -eu -o pipefail -c
.DEFAULT_GOAL := build

ARTIFACT_DIR := $(CURDIR)/.artifacts
ANYTTY_BIN := $(ARTIFACT_DIR)/bin/anytty
FLUTTER_DIR := $(CURDIR)/clients/flutter
ANDROID_ARTIFACT_DIR := $(ARTIFACT_DIR)/android
RELEASE_VERSION ?=
DESKTOP_LISTEN ?= 0.0.0.0:8787
DESKTOP_TOKEN ?= devtoken
DESKTOP_SOURCE ?= screen
DESKTOP_FPS ?= 30
DESKTOP_BITRATE ?= 8000

.PHONY: build release sync-version test test-clients test-android test-release local-web-bundle public-check clean desktop-helper desktop-host

build:
	mkdir -p "$(dir $(ANYTTY_BIN))"
	GOWORK=off go build -trimpath -o "$(ANYTTY_BIN)" ./cmd/anytty

sync-version:
	scripts/sync-version-files.sh

release: sync-version
	eval "$$(scripts/version-info.sh)"; tag="$(if $(RELEASE_VERSION),$(RELEASE_VERSION),$$ANYTTY_RELEASE_TAG)"; scripts/build-release-artifacts.sh "$$tag"

test:
	scripts/test-install.sh
	GOWORK=off go test ./... -count=1

test-release:
	scripts/test-release-artifacts.sh

test-clients:
	npm run test
	npm run typecheck
	npm run build
	GOWORK=off go run ./internal/cmd/localwebbundle --check

local-web-bundle:
	npm run build --workspace @anytty/web
	GOWORK=off go run ./internal/cmd/localwebbundle

# Development-only desktop host: builds the ScreenCaptureKit helper, then runs
# the token-protected HTTP signaling harness. See
# clients/flutter/docs/remote-desktop.md for permissions and client defines.
desktop-helper:
	scripts/build-screen-capture.sh

desktop-host: desktop-helper
	GOWORK=off go run ./cmd/anytty-desktop-host \
		-listen "$(DESKTOP_LISTEN)" \
		-token "$(DESKTOP_TOKEN)" \
		-source "$(DESKTOP_SOURCE)" \
		-fps "$(DESKTOP_FPS)" \
		-bitrate "$(DESKTOP_BITRATE)" \
		-inject

test-android:
	cd "$(FLUTTER_DIR)" && flutter pub get
	cd "$(FLUTTER_DIR)" && flutter test
	eval "$$(scripts/version-info.sh)"; cd "$(FLUTTER_DIR)" && flutter build apk --release --build-name="$$ANYTTY_RELEASE_VERSION" --build-number="$$ANYTTY_BUILD_NUMBER" --target-platform android-arm64 --split-per-abi
	mkdir -p "$(ANDROID_ARTIFACT_DIR)"
	cp "$(FLUTTER_DIR)/build/app/outputs/flutter-apk/app-arm64-v8a-release.apk" "$(ANDROID_ARTIFACT_DIR)/anytty-arm64-v8a-release.apk"
	ANYTTY_ANDROID_EXPECTED_ABIS=arm64-v8a scripts/verify-flutter-android-apk-boundary.sh "$(ANDROID_ARTIFACT_DIR)/anytty-arm64-v8a-release.apk"

public-check:
	npm run public:check

clean:
	rm -rf "$(ARTIFACT_DIR)" clients/ui/dist clients/web/dist clients/flutter/build

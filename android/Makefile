# Android client tasks. Skips gracefully (exit 0) when the toolchain is missing unless STRICT=1.
SHELL := /bin/bash
.PHONY: fmt lint test build apk check live-smoke

STRICT ?= 0
GRADLEW := ./gradlew
DIST_DIR := ../dist/apk
APK_OUT := $(DIST_DIR)/catan-island.apk
# `make live-smoke`: the server the live contract smoke runs against (start it with `make dev` from the repo root).
LIVE_URL ?= http://localhost:8080
# Server baked into the APK (Gradle property catan.serverUrl). Empty = the build's default, http://10.0.2.2:8080
# (the host as seen from the emulator); a real deployment must set it, because release builds cannot change it later.
SERVER_URL ?=

# --- Toolchain detection ---------------------------------------------------
ifeq ($(strip $(JAVA_HOME)),)
  JAVA_HOME := $(shell /usr/libexec/java_home -v 17 2>/dev/null)
endif
# Homebrew's keg-only openjdk@17 is invisible to java_home unless registered; fall back to it directly.
BREW_JDK17 := /opt/homebrew/opt/openjdk@17/libexec/openjdk.jdk/Contents/Home
ifeq ($(strip $(JAVA_HOME)),)
  ifneq ($(wildcard $(BREW_JDK17)/bin/java),)
    JAVA_HOME := $(BREW_JDK17)
  endif
endif

ifeq ($(strip $(ANDROID_HOME)),)
  ifneq ($(strip $(ANDROID_SDK_ROOT)),)
    ANDROID_HOME := $(ANDROID_SDK_ROOT)
  else ifneq ($(wildcard $(HOME)/Library/Android/sdk),)
    ANDROID_HOME := $(HOME)/Library/Android/sdk
  endif
endif

ifneq ($(strip $(JAVA_HOME)),)
  export JAVA_HOME
endif
ifneq ($(strip $(ANDROID_HOME)),)
  export ANDROID_HOME
endif

ifeq ($(strip $(JAVA_HOME)),)
  SKIP_REASON := no JDK 17 (JAVA_HOME unset and /usr/libexec/java_home -v 17 failed)
else ifeq ($(strip $(ANDROID_HOME)),)
  SKIP_REASON := no Android SDK (ANDROID_HOME/ANDROID_SDK_ROOT unset and ~/Library/Android/sdk missing)
else ifeq ($(wildcard $(CURDIR)/gradlew),)
  SKIP_REASON := ./gradlew missing
endif

# Prefix for every recipe: fail (STRICT=1) or skip with exit 0 when the toolchain is incomplete.
GUARD = if [ -n "$(SKIP_REASON)" ]; then \
  if [ "$(STRICT)" = "1" ]; then echo "ERROR android: $(SKIP_REASON) — run scripts/setup-android.sh" >&2; exit 1; fi; \
  echo "SKIP android: $(SKIP_REASON) — run scripts/setup-android.sh"; exit 0; \
fi

# --- Targets ---------------------------------------------------------------
fmt:
	@$(GUARD); $(GRADLEW) ktlintFormat

lint:
	@$(GUARD); $(GRADLEW) ktlintCheck lintDebug

test:
	@$(GUARD); $(GRADLEW) testDebugUnitTest

build:
	@$(GUARD); $(GRADLEW) assembleDebug

check:
	@$(GUARD); $(GRADLEW) ktlintCheck lintDebug testDebugUnitTest assembleDebug

# Live contract smoke: the real client stack (REST, WebSocket, repository) against a running dev server, decoding
# responses strictly so backend fields the 1.0.0 models lack fail loudly. Not part of check (needs a server).
live-smoke:
	@$(GUARD); $(GRADLEW) testDebugUnitTest --tests 'io.github.superfive666.catanisland.live.*' '-Pcatan.liveUrl=$(LIVE_URL)'

apk:
	@set -euo pipefail; $(GUARD); \
	$(GRADLEW) assembleRelease $(if $(SERVER_URL),'-Pcatan.serverUrl=$(SERVER_URL)'); \
	src=$$(ls app/build/outputs/apk/release/*.apk 2>/dev/null | head -n 1); \
	if [ -z "$$src" ]; then echo "ERROR android: no release APK under app/build/outputs/apk/release" >&2; exit 1; fi; \
	mkdir -p "$(DIST_DIR)"; \
	cp "$$src" "$(APK_OUT)"; \
	version_name=$$(grep '^VERSION_NAME=' version.properties | cut -d= -f2-); \
	version_code=$$(grep '^VERSION_CODE=' version.properties | cut -d= -f2-); \
	sha=$$(shasum -a 256 "$(APK_OUT)" | cut -d' ' -f1); \
	size=$$(stat -f%z "$(APK_OUT)" 2>/dev/null || wc -c < "$(APK_OUT)" | tr -d ' '); \
	printf '{"version_name": "%s", "version_code": %s, "sha256": "%s", "size_bytes": %s}\n' \
		"$$version_name" "$$version_code" "$$sha" "$$size" > "$(APK_OUT).json"; \
	echo "APK: $(APK_OUT) ($$size bytes, sha256 $$sha)"

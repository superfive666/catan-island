#!/usr/bin/env bash
# One-step, idempotent, user-level (no sudo) Android toolchain setup for macOS + Homebrew.
# Installs JDK 17, Gradle, a PINNED Android command-line tools release, the SDK packages, and the Gradle wrapper.
#
#   scripts/setup-android.sh                  # build toolchain only (what `make -C android check` needs)
#   scripts/setup-android.sh --with-emulator  # + emulator, system image and the `catan-island` AVD
#
# Why cmdline-tools are pinned instead of `brew install --cask android-commandlinetools`: the newest cmdline-tools
# write SDK package metadata (package.xml, SDK XML v4) that AGP 8.7.x cannot fully read, which surfaces as warnings
# or missing-platform errors at build time. Release 13.0 (build 11479570) is contemporary with AGP 8.7.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
ANDROID_DIR="$REPO_ROOT/android"
SDK_ROOT="${ANDROID_HOME:-$HOME/Library/Android/sdk}"
GRADLE_VERSION="8.11.1"
CMDLINE_TOOLS_BUILD="11479570"
CMDLINE_TOOLS_VERSION="13.0"
CMDLINE_TOOLS_SHA256="6b683a30c6c1c29c025d4aa764b290a5c173ef5e4c43be081faadf9ce0517370"
SDK_PACKAGES=("platform-tools" "platforms;android-35" "build-tools;35.0.0")
AVD_NAME="catan-island"
AVD_DEVICE="pixel_7"

WITH_EMULATOR=0
for arg in "$@"; do
  case "$arg" in
    --with-emulator) WITH_EMULATOR=1 ;;
    -h | --help) sed -n '2,10p' "${BASH_SOURCE[0]}"; exit 0 ;;
    *) echo "unknown argument: $arg" >&2; exit 2 ;;
  esac
done

step() { printf '\n==> %s\n' "$*"; }

command -v brew >/dev/null 2>&1 || { echo "Homebrew is required: https://brew.sh" >&2; exit 1; }

step "Installing openjdk@17 and gradle (brew)"
for formula in openjdk@17 gradle; do
  brew list --formula "$formula" >/dev/null 2>&1 || brew install "$formula"
done

JAVA_HOME="$(brew --prefix openjdk@17)/libexec/openjdk.jdk/Contents/Home"
export JAVA_HOME
export PATH="$JAVA_HOME/bin:$PATH"
step "Using JAVA_HOME=$JAVA_HOME"

# Register the JDK where /usr/libexec/java_home looks (user-level, no sudo) so `java_home -v 17` finds it.
USER_JVMS="$HOME/Library/Java/JavaVirtualMachines"
if ! /usr/libexec/java_home -v 17 >/dev/null 2>&1; then
  step "Registering openjdk@17 in $USER_JVMS"
  mkdir -p "$USER_JVMS"
  ln -sfn "$(brew --prefix openjdk@17)/libexec/openjdk.jdk" "$USER_JVMS/openjdk-17.jdk"
fi

step "Creating SDK root at $SDK_ROOT"
mkdir -p "$SDK_ROOT"
export ANDROID_HOME="$SDK_ROOT"

CMDLINE_DIR="$SDK_ROOT/cmdline-tools/$CMDLINE_TOOLS_VERSION"
SDKMANAGER="$CMDLINE_DIR/bin/sdkmanager"
AVDMANAGER="$CMDLINE_DIR/bin/avdmanager"
if [[ -x "$SDKMANAGER" ]]; then
  step "cmdline-tools $CMDLINE_TOOLS_VERSION already present"
else
  step "Installing pinned cmdline-tools $CMDLINE_TOOLS_VERSION (build $CMDLINE_TOOLS_BUILD)"
  dl="$(mktemp -d)"
  zip="$dl/cmdline-tools.zip"
  curl -fsSL --retry 3 -o "$zip" \
    "https://dl.google.com/android/repository/commandlinetools-mac-${CMDLINE_TOOLS_BUILD}_latest.zip"
  echo "$CMDLINE_TOOLS_SHA256  $zip" | shasum -a 256 -c - >/dev/null \
    || { echo "cmdline-tools checksum mismatch" >&2; rm -rf "$dl"; exit 1; }
  unzip -q "$zip" -d "$dl"
  mkdir -p "$SDK_ROOT/cmdline-tools"
  rm -rf "$CMDLINE_DIR"
  mv "$dl/cmdline-tools" "$CMDLINE_DIR"
  rm -rf "$dl"
fi
step "Using sdkmanager at $SDKMANAGER"

if [[ "$(uname -m)" == "arm64" ]]; then ABI="arm64-v8a"; else ABI="x86_64"; fi
SYSTEM_IMAGE="system-images;android-35;google_apis;$ABI"
if [[ "$WITH_EMULATOR" == "1" ]]; then
  SDK_PACKAGES+=("emulator" "$SYSTEM_IMAGE")
fi

step "Accepting Android SDK licenses"
# `yes` dies of SIGPIPE when sdkmanager stops reading; don't let pipefail treat that as failure.
{ yes || true; } | "$SDKMANAGER" --sdk_root="$SDK_ROOT" --licenses >/dev/null

step "Installing SDK packages: ${SDK_PACKAGES[*]}"
"$SDKMANAGER" --sdk_root="$SDK_ROOT" "${SDK_PACKAGES[@]}"

if [[ "$WITH_EMULATOR" == "1" ]]; then
  if "$AVDMANAGER" list avd -c 2>/dev/null | grep -qx "$AVD_NAME"; then
    step "AVD '$AVD_NAME' already present"
  else
    step "Creating AVD '$AVD_NAME' ($AVD_DEVICE)"
    echo no | "$AVDMANAGER" create avd -n "$AVD_NAME" -d "$AVD_DEVICE" \
      -k "$SYSTEM_IMAGE"
  fi
fi

if [[ -x "$ANDROID_DIR/gradlew" ]]; then
  step "Gradle wrapper already present"
else
  step "Generating Gradle wrapper $GRADLE_VERSION"
  # Generate in an empty scratch project so the host gradle (possibly a newer major) never
  # has to configure the Android build; keep the committed gradle-wrapper.properties.
  scratch="$(mktemp -d)"
  trap 'rm -rf "$scratch"' EXIT
  touch "$scratch/settings.gradle"
  (cd "$scratch" && gradle wrapper --gradle-version "$GRADLE_VERSION" --distribution-type bin --quiet)
  mkdir -p "$ANDROID_DIR/gradle/wrapper"
  cp "$scratch/gradlew" "$scratch/gradlew.bat" "$ANDROID_DIR/"
  cp "$scratch/gradle/wrapper/gradle-wrapper.jar" "$ANDROID_DIR/gradle/wrapper/"
  [[ -f "$ANDROID_DIR/gradle/wrapper/gradle-wrapper.properties" ]] \
    || cp "$scratch/gradle/wrapper/gradle-wrapper.properties" "$ANDROID_DIR/gradle/wrapper/"
  chmod +x "$ANDROID_DIR/gradlew"
fi

step "Done. Add these to your shell profile (not modified automatically):"
cat <<EXPORTS
export JAVA_HOME="$JAVA_HOME"
export ANDROID_HOME="$SDK_ROOT"
export PATH="\$JAVA_HOME/bin:\$ANDROID_HOME/platform-tools:\$ANDROID_HOME/emulator:\$PATH"
EXPORTS

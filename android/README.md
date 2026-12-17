# Android client

Gradle project with a single `:app` module: Kotlin + Jetpack Compose, OkHttp, kotlinx.serialization and Credential
Manager (Google ID), the same toolchain as the sister monopoly project (AGP 8.7, Kotlin 2.0, SDK 35, JDK 17).

**Landscape-only.** `MainActivity` is locked with `android:screenOrientation="landscape"` and the manifest requires
`android.hardware.screen.landscape`. Every screen is laid out for a landscape phone through `LandscapeFrame` (stage
on the left, thumb-zone dock on the right). There is no portrait layout, and none may be added.

| Command | What it does |
|---|---|
| `make check` | ktlint, Android lint (warnings are errors), unit tests, debug APK; skips without JDK 17 / SDK |
| `make check STRICT=1` | the same, but a missing toolchain fails |
| `make apk [SERVER_URL=https://…]` | release APK → `../dist/apk/catan-island.apk` + `.json` metadata |

Setup: `../scripts/setup-android.sh` (idempotent, no sudo). Unit tests read fixtures straight from
`../contracts/examples`, so model drift fails the build.

Release signing comes from the environment only: `CATAN_KEYSTORE_PATH`, `CATAN_KEYSTORE_PASSWORD`,
`CATAN_KEY_ALIAS`, `CATAN_KEY_PASSWORD`. Without them the release APK is debug-signed (fine for sideloading).

Scaffold status: title screen only. Login, lobby, the island table, trade and reconnect UX are wp/android
(docs/WORKPACKAGES.md).

import java.util.Properties

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.kotlin.android)
    alias(libs.plugins.kotlin.compose)
    alias(libs.plugins.kotlin.serialization)
}

// Single source of truth for versioning, shared with the Makefile `apk` target.
val versionProps = Properties().apply {
    rootProject.file("version.properties").inputStream().use { load(it) }
}

val defaultServerUrl: String = providers.gradleProperty("catan.serverUrl")
    .getOrElse("http://10.0.2.2:8080")

// Release builds only get the localhost cleartext exemption when the baked server is plain http (local demo).
val releaseNetworkConfig = if (defaultServerUrl.startsWith("https://")) {
    "@xml/network_security_config"
} else {
    "@xml/network_security_config_dev"
}

// Release signing is injected via environment only; secrets never live in the repo.
val releaseSigningEnvKeys = listOf(
    "CATAN_KEYSTORE_PATH",
    "CATAN_KEYSTORE_PASSWORD",
    "CATAN_KEY_ALIAS",
    "CATAN_KEY_PASSWORD",
)
val releaseSigningEnv: Map<String, String?> = releaseSigningEnvKeys.associateWith {
    providers.environmentVariable(it).orNull?.takeIf(String::isNotBlank)
}
val hasReleaseSigning: Boolean = releaseSigningEnv.values.all { it != null }

android {
    namespace = "io.github.superfive666.catanisland"
    compileSdk = 35
    // Pinned to what scripts/setup-android.sh installs.
    buildToolsVersion = "35.0.0"

    defaultConfig {
        applicationId = "io.github.superfive666.catanisland"
        minSdk = 26
        targetSdk = 35
        versionCode = versionProps.getProperty("VERSION_CODE").toInt()
        versionName = versionProps.getProperty("VERSION_NAME")
        // The app's languages (docs/GLOSSARY.md); libraries' other translations would mix languages on one screen.
        resourceConfigurations += listOf("en", "zh-rCN")

        val escapedUrl = defaultServerUrl.replace("\\", "\\\\").replace("\"", "\\\"")
        buildConfigField("String", "DEFAULT_SERVER_URL", "\"$escapedUrl\"")
    }

    signingConfigs {
        if (hasReleaseSigning) {
            create("release") {
                storeFile = file(releaseSigningEnv.getValue("CATAN_KEYSTORE_PATH")!!)
                storePassword = releaseSigningEnv.getValue("CATAN_KEYSTORE_PASSWORD")
                keyAlias = releaseSigningEnv.getValue("CATAN_KEY_ALIAS")
                keyPassword = releaseSigningEnv.getValue("CATAN_KEY_PASSWORD")
            }
        }
    }

    buildTypes {
        debug {
            manifestPlaceholders["networkSecurityConfig"] = "@xml/network_security_config_dev"
        }
        release {
            manifestPlaceholders["networkSecurityConfig"] = releaseNetworkConfig
            isMinifyEnabled = true
            proguardFiles(
                getDefaultProguardFile("proguard-android-optimize.txt"),
                "proguard-rules.pro",
            )
            signingConfig = signingConfigs.getByName(if (hasReleaseSigning) "release" else "debug")
        }
    }

    // The in-app language switch needs every language on the device: a Play bundle must not split them off.
    bundle {
        language {
            enableSplit = false
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    lint {
        // Zero-warning policy; dependency versions are pinned deliberately to the AGP 8.7 toolchain.
        warningsAsErrors = true
        abortOnError = true
        // OldTargetApi likewise: it compares targetSdk with the newest platform installed in the SDK, so its verdict
        // follows whatever the machine (a CI runner image) preinstalls; raising targetSdk is a deliberate upgrade.
        disable += setOf("GradleDependency", "AndroidGradlePluginVersion", "NewerVersionAvailable", "OldTargetApi")
    }

    testOptions {
        // Robolectric runs the Compose UI tests on the JVM, so `make check` exercises them without an emulator.
        unitTests.isIncludeAndroidResources = true
        unitTests.all {
            // Contract fixtures are read straight from the repo so new examples are picked up automatically.
            val contractsDir = rootProject.file("../contracts").absolutePath
            it.systemProperty("catan.contractsDir", contractsDir)
            it.inputs.dir(contractsDir).withPropertyName("contracts")
            // `make live-smoke`: the live-server smoke test runs only when a server URL is given, and never from cache.
            val liveUrl = providers.gradleProperty("catan.liveUrl").getOrElse("")
            it.systemProperty("catan.liveUrl", liveUrl)
            if (liveUrl.isNotEmpty()) it.outputs.upToDateWhen { false }
        }
    }
}

// ktlint runs from a pinned CLI artifact instead of a third-party Gradle plugin; rules live in android/.editorconfig.
val ktlint: Configuration by configurations.creating

val ktlintSources = listOf("src/**/*.kt", "*.kts", "../*.kts")

tasks.register<JavaExec>("ktlintCheck") {
    group = "verification"
    description = "Checks Kotlin code style."
    classpath = ktlint
    mainClass.set("com.pinterest.ktlint.Main")
    args(ktlintSources)
}

tasks.register<JavaExec>("ktlintFormat") {
    group = "formatting"
    description = "Formats Kotlin code."
    classpath = ktlint
    mainClass.set("com.pinterest.ktlint.Main")
    jvmArgs("--add-opens=java.base/java.lang=ALL-UNNAMED")
    args(listOf("-F") + ktlintSources)
}

kotlin {
    jvmToolchain(17)
}

dependencies {
    implementation(platform(libs.androidx.compose.bom))
    implementation(libs.androidx.core.ktx)
    implementation(libs.androidx.activity.compose)
    implementation(libs.androidx.lifecycle.runtime.compose)
    implementation(libs.androidx.lifecycle.viewmodel.compose)
    implementation(libs.androidx.compose.ui)
    implementation(libs.androidx.compose.ui.tooling.preview)
    implementation(libs.androidx.compose.material3)
    implementation(libs.androidx.compose.material.icons.core)
    implementation(libs.androidx.credentials)
    implementation(libs.androidx.credentials.play.services)
    implementation(libs.google.googleid)
    implementation(libs.kotlinx.coroutines.android)
    implementation(libs.kotlinx.serialization.json)
    implementation(libs.okhttp)
    debugImplementation(libs.androidx.compose.ui.tooling)
    debugImplementation(libs.androidx.compose.ui.test.manifest)

    testImplementation(libs.junit)
    testImplementation(libs.kotlinx.coroutines.test)
    testImplementation(libs.okhttp.mockwebserver)
    testImplementation(libs.robolectric)
    testImplementation(platform(libs.androidx.compose.bom))
    testImplementation(libs.androidx.compose.ui.test.junit4)

    ktlint(libs.ktlint.cli) {
        attributes { attribute(Bundling.BUNDLING_ATTRIBUTE, objects.named(Bundling.EXTERNAL)) }
    }
}

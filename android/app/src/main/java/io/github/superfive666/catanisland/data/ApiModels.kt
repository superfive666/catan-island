package io.github.superfive666.catanisland.data

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json

/** Mirrors components.schemas.AuthConfig in contracts/openapi.yaml. */
@Serializable
data class AuthConfig(
    @SerialName("google_client_id") val googleClientId: String,
    @SerialName("dev_login_enabled") val devLoginEnabled: Boolean,
)

/** Mirrors components.schemas.AppRelease in contracts/openapi.yaml. */
@Serializable
data class AppRelease(
    @SerialName("version_name") val versionName: String,
    @SerialName("version_code") val versionCode: Int,
    val sha256: String,
    @SerialName("size_bytes") val sizeBytes: Long,
    val url: String,
)

/** The one JSON configuration for server payloads: unknown fields are ignored so additive contract changes are safe. */
val ApiJson: Json = Json { ignoreUnknownKeys = true }

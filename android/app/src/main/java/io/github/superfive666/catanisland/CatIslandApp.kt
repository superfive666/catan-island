package io.github.superfive666.catanisland

import android.app.Application
import android.content.Context
import android.net.ConnectivityManager
import android.net.Network
import android.util.Log
import io.github.superfive666.catanisland.audio.SilentOutput
import io.github.superfive666.catanisland.audio.SoundBoard
import io.github.superfive666.catanisland.audio.SoundPoolOutput
import io.github.superfive666.catanisland.data.CatIslandRepository
import io.github.superfive666.catanisland.data.KeystoreSessionStore
import io.github.superfive666.catanisland.data.MemorySettingsStore
import io.github.superfive666.catanisland.data.PrefsSettingsStore
import io.github.superfive666.catanisland.data.SessionStore
import io.github.superfive666.catanisland.data.net.ApiClient
import io.github.superfive666.catanisland.data.net.GameSocket
import io.github.superfive666.catanisland.data.net.SafeLoggingInterceptor
import io.github.superfive666.catanisland.i18n.LanguageSetting
import java.util.concurrent.TimeUnit
import kotlinx.coroutines.CoroutineExceptionHandler
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.launch
import okhttp3.OkHttpClient

/**
 * Process-wide singletons (manual DI: the graph is small and fixed). [serverUrl] and [sessions] are parameters so
 * tests can point the whole app at a local mock server with an in-memory session; [sounds] defaults to a silent
 * board with in-memory settings for the same reason, and [language] to an in-memory choice that follows the phone.
 */
class AppContainer(
    val serverUrl: String,
    sessions: SessionStore,
    debugLog: Boolean = false,
    val sounds: SoundBoard = SoundBoard(MemorySettingsStore(), SilentOutput),
    val language: LanguageSetting = LanguageSetting(MemorySettingsStore()),
) {
    /** Lives as long as the process. A failed background job is logged, not fatal: each has another path back. */
    val appScope = CoroutineScope(
        SupervisorJob() + Dispatchers.Main.immediate +
            CoroutineExceptionHandler { _, e -> Log.e(LOG_TAG, "background job failed", e) },
    )

    private val http: OkHttpClient = OkHttpClient.Builder()
        .connectTimeout(CONNECT_TIMEOUT_S, TimeUnit.SECONDS)
        .readTimeout(READ_TIMEOUT_S, TimeUnit.SECONDS)
        .callTimeout(CALL_TIMEOUT_S, TimeUnit.SECONDS)
        // Client pings find half-open sockets (after a network switch) sooner than the server's 30 s ping.
        .pingInterval(PING_INTERVAL_S, TimeUnit.SECONDS)
        .apply { if (debugLog) addInterceptor(SafeLoggingInterceptor { Log.d(LOG_TAG, it) }) }
        .build()

    private lateinit var repositoryRef: CatIslandRepository

    /** REST client, for screens that need calls outside the repository (login options). */
    val api = ApiClient(
        http = http,
        baseUrl = { serverUrl },
        token = { repositoryRef.currentToken() },
        onUnauthorized = { repositoryRef.onSessionRejected() },
    )

    private val socket = GameSocket(
        http = http,
        baseUrl = { serverUrl },
        scope = appScope,
        onUnauthorized = { repositoryRef.onSessionRejected() },
    )

    val repository = CatIslandRepository(
        api,
        socket,
        sessions,
        appScope,
        onDropped = { Log.e(LOG_TAG, "realtime message dropped", it) },
    ).also { repositoryRef = it }

    /** Foreground/background across activity instances: sounds stop at once, realtime pauses after a grace. */
    val presence = AppPresence(
        scope = appScope,
        graceMs = AppPresence.BACKGROUND_GRACE_MS,
        onForeground = {
            sounds.foreground = true
            repository.resumeRealtime()
        },
        onBackground = { sounds.foreground = false },
        pause = { repository.pauseRealtime() },
    )

    private companion object {
        const val LOG_TAG = "CatIslandNet"
        const val CONNECT_TIMEOUT_S = 10L
        const val READ_TIMEOUT_S = 20L
        const val CALL_TIMEOUT_S = 30L
        const val PING_INTERVAL_S = 20L
    }
}

/** Owns the [AppContainer]; reconnects realtime as soon as the network comes back. */
class CatIslandApp : Application() {
    lateinit var container: AppContainer
        private set

    override fun onCreate() {
        super.onCreate()
        val settings = PrefsSettingsStore(this)
        container = AppContainer(
            BuildConfig.DEFAULT_SERVER_URL,
            KeystoreSessionStore(this),
            BuildConfig.DEBUG,
            SoundBoard(settings, SoundPoolOutput(this)),
            LanguageSetting(settings),
        )
        container.appScope.launch { container.repository.restore() }
        getSystemService(ConnectivityManager::class.java)?.registerDefaultNetworkCallback(
            object : ConnectivityManager.NetworkCallback() {
                override fun onAvailable(network: Network) {
                    container.appScope.launch { container.repository.reconnectNow() }
                }
            },
        )
    }
}

/** The [AppContainer] from any context. */
val Context.container: AppContainer get() = (applicationContext as CatIslandApp).container

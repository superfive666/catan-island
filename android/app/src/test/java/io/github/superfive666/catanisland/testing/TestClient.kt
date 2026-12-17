package io.github.superfive666.catanisland.testing

import io.github.superfive666.catanisland.data.AuthState
import io.github.superfive666.catanisland.data.CatIslandRepository
import io.github.superfive666.catanisland.data.SessionStore
import io.github.superfive666.catanisland.data.net.ApiClient
import io.github.superfive666.catanisland.data.net.Backoff
import io.github.superfive666.catanisland.data.net.GameSocket
import io.github.superfive666.catanisland.data.net.RetryPolicy
import kotlin.random.Random
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.flow.Flow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.runBlocking
import kotlinx.coroutines.withTimeout
import okhttp3.OkHttpClient

/** The real client stack (ApiClient + GameSocket + repository) pointed at [url], with an in-memory session. */
class TestClient(url: String, val sessions: MemorySessionStore = MemorySessionStore()) {
    val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val http = OkHttpClient()
    lateinit var repo: CatIslandRepository
        private set

    val api = ApiClient(http, { url }, { repo.currentToken() }, { repo.onSessionRejected() }, RetryPolicy.NONE)

    init {
        val socket = GameSocket(http, { url }, scope, Backoff(baseMs = 10, maxMs = 40, random = Random(3)))
        repo = CatIslandRepository(api, socket, sessions, scope)
    }

    /** Signs in through dev login and waits for the session. */
    fun signIn(username: String) = runBlocking {
        repo.loginDev(username)
        await(repo.auth) { it is AuthState.SignedIn }
    }

    fun close() {
        repo.pauseRealtime()
        scope.cancel()
    }
}

/** A [SessionStore] in memory (the Keystore needs a device). */
class MemorySessionStore(private var token: String? = null) : SessionStore {
    override fun load(): String? = token

    override fun save(token: String) {
        this.token = token
    }

    override fun clear() {
        token = null
    }
}

/** Waits up to 5 s for [flow] to emit a value matching [predicate]. */
suspend fun <T> await(flow: Flow<T>, predicate: (T) -> Boolean): T = withTimeout(TIMEOUT_MS) { flow.first(predicate) }

const val TIMEOUT_MS = 5_000L

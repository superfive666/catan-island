package io.github.superfive666.catanisland.data

import io.github.superfive666.catanisland.data.net.Action
import io.github.superfive666.catanisland.data.net.ActionRequest
import io.github.superfive666.catanisland.data.net.ApiClient
import io.github.superfive666.catanisland.data.net.ApiException
import io.github.superfive666.catanisland.data.net.CloseReason
import io.github.superfive666.catanisland.data.net.ConnectionState
import io.github.superfive666.catanisland.data.net.CreateRoomRequest
import io.github.superfive666.catanisland.data.net.ErrorCode
import io.github.superfive666.catanisland.data.net.GameResult
import io.github.superfive666.catanisland.data.net.GameSocket
import io.github.superfive666.catanisland.data.net.Island
import io.github.superfive666.catanisland.data.net.ProfileUpdate
import io.github.superfive666.catanisland.data.net.Room
import io.github.superfive666.catanisland.data.net.RoomStatus
import io.github.superfive666.catanisland.data.net.Session
import io.github.superfive666.catanisland.data.net.User
import io.github.superfive666.catanisland.data.net.WsMessage
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock

/** Who is signed in. */
sealed interface AuthState {
    /** Checking a saved session with the server. */
    data object Restoring : AuthState

    /** No session; [expired] if the server just rejected the saved one. */
    data class SignedOut(val expired: Boolean = false) : AuthState

    /** A saved session exists but the server could not be reached to confirm it. */
    data class Unreachable(val error: ApiException) : AuthState

    /** Signed in as [user]. */
    data class SignedIn(val user: User) : AuthState
}

/** One-off messages for the UI. */
sealed interface Notice {
    /** The caller's room closed for [reason] ([result] only when a game finished). */
    data class RoomClosed(val number: String, val reason: CloseReason, val result: GameResult?) : Notice

    /** The caller's room ended while the app was disconnected. */
    data object RoomEndedAway : Notice
}

/**
 * Single source of truth for session, profile, room and game. Screens observe the flows and call the suspend
 * commands; every command throws [ApiException] (or [IllegalArgumentException] for invalid input) for the caller to
 * present.
 *
 * Realtime state arrives over [GameSocket]; REST responses go through the same pure [reduce], so the newest snapshot
 * wins whichever channel delivered it first. The client keeps no game state of its own beyond the latest view.
 */
class CatIslandRepository(
    private val api: ApiClient,
    private val socket: GameSocket,
    private val sessions: SessionStore,
    private val scope: CoroutineScope,
    /** Told about a realtime message that was dropped because handling it failed (logging only). */
    private val onDropped: (Throwable) -> Unit = {},
    /** Local monotonic clock stamped on every game snapshot as it arrives. */
    private val monotonicMs: () -> Long = { System.nanoTime() / NANOS_PER_MS },
) {
    private val _auth = MutableStateFlow<AuthState>(AuthState.Restoring)
    private val _roomGame = MutableStateFlow(RoomGame())
    private val _notices = MutableSharedFlow<Notice>(
        extraBufferCapacity = NOTICE_BUFFER,
        onBufferOverflow = BufferOverflow.DROP_OLDEST,
    )
    private val stateLock = Mutex()
    private val islandLock = Mutex()
    private val _gameReceipts = MutableStateFlow(0L)

    /** A hello arrived and its connect snapshot has not yet: the next `game.state` is a catch-up (one socket reads). */
    @Volatile
    private var connectSnapshotDue = false

    /** Profile writes, so a profile read racing one can tell it is stale. */
    private val profileWrites = WriteTracker()

    /** Room membership changes (create, join, leave), likewise for [syncRoom]. */
    private val roomWrites = WriteTracker()

    @Volatile
    private var islandCache: Island? = null

    @Volatile
    private var token: String? = null

    /** True while [logout] revokes the session: a 401 from a call racing it is ours, not an expiry. */
    @Volatile
    private var signingOut = false

    /** Session state. */
    val auth: StateFlow<AuthState> = _auth.asStateFlow()

    /** The caller's room and game. */
    val roomGame: StateFlow<RoomGame> = _roomGame.asStateFlow()

    /** One-off notices. */
    val notices: SharedFlow<Notice> = _notices.asSharedFlow()

    /**
     * Counts every `game.state` push received, including duplicates the reducer drops: proof the realtime channel
     * delivers game snapshots, for the game screen's stall detection (a reconnect that resends the held version
     * still counts).
     */
    val gameReceipts: StateFlow<Long> = _gameReceipts.asStateFlow()

    /** Realtime connection state. */
    val connection: StateFlow<ConnectionState> get() = socket.state

    /** Bearer token for [ApiClient]; never exposed to UI code. */
    internal fun currentToken(): String? = token

    init {
        scope.launch { socket.messages.collect { onMessage(it) } }
    }

    // ---- session ----

    /** Restores a saved session at startup (or retries after [AuthState.Unreachable]). */
    suspend fun restore() {
        val saved = token ?: sessions.load()
        if (saved == null) {
            _auth.value = AuthState.SignedOut()
            return
        }
        token = saved
        _auth.value = AuthState.Restoring
        try {
            _auth.value = AuthState.SignedIn(api.me())
            afterSignIn()
        } catch (e: ApiException) {
            if (e is ApiException.Server && e.code == ErrorCode.UNAUTHENTICATED) {
                signOutLocally(expired = true)
            } else {
                _auth.value = AuthState.Unreachable(e)
            }
        }
    }

    /** Dev login (development servers only). */
    suspend fun loginDev(username: String) = adopt(api.loginDev(username))

    /** Exchanges a Google ID token for a session. */
    suspend fun loginGoogle(idToken: String) = adopt(api.loginGoogle(idToken))

    /** Revokes the session on the server (best effort) and forgets it locally. */
    suspend fun logout() {
        signingOut = true
        try {
            bestEffort { api.logout() }
            signOutLocally(expired = false)
        } finally {
            signingOut = false
        }
    }

    /** Called by the HTTP and WS layers when the server rejects the session. */
    fun onSessionRejected() {
        if (token == null || signingOut) return
        scope.launch { signOutLocally(expired = true) }
    }

    private suspend fun adopt(session: Session) {
        sessions.save(session.token)
        token = session.token
        _auth.value = AuthState.SignedIn(session.user)
        afterSignIn()
    }

    private suspend fun afterSignIn() {
        socket.start(token ?: return)
        bestEffort { syncRoom() }
    }

    private suspend fun signOutLocally(expired: Boolean) {
        socket.stop()
        sessions.clear()
        token = null
        apply(RoomGameInput.Cleared)
        _auth.value = AuthState.SignedOut(expired)
    }

    // ---- profile ----

    /**
     * Re-fetches the profile (e.g. after a game, for the new record). A read that overlapped a profile write is
     * dropped: the server may have answered it before the write, and applying it last would put the old nickname
     * back over the one the user just saved.
     */
    suspend fun refreshMe() {
        val mark = profileWrites.beginRead()
        val user = api.me()
        _auth.update {
            if (it is AuthState.SignedIn && profileWrites.isFresh(mark)) AuthState.SignedIn(user) else it
        }
    }

    /** Updates nickname and/or gender. */
    suspend fun updateProfile(update: ProfileUpdate) {
        // Any refresh overlapping this write is stale (see refreshMe).
        profileWrites.write {
            val user = api.updateMe(update)
            _auth.update { if (it is AuthState.SignedIn) AuthState.SignedIn(user) else it }
        }
    }

    // ---- connection ----

    /** Resumes realtime updates (app in the foreground); no-op when signed out or already running. */
    fun resumeRealtime() {
        if (retryRestoreIfUnreachable()) return
        val t = token ?: return
        if (_auth.value !is AuthState.SignedIn) return
        if (socket.isRunning) socket.reconnectNow() else socket.start(t)
    }

    /** Pauses realtime updates (app in the background); the server auto-plays the seat on timeout meanwhile. */
    fun pauseRealtime() = socket.stop()

    /** Skips the reconnect backoff; re-checks a saved session the server could not confirm yet. */
    fun reconnectNow() {
        if (!retryRestoreIfUnreachable()) socket.reconnectNow()
    }

    private fun retryRestoreIfUnreachable(): Boolean {
        if (_auth.value !is AuthState.Unreachable) return false
        scope.launch { if (_auth.value is AuthState.Unreachable) restore() }
        return true
    }

    // ---- rooms ----

    /** Re-reads the caller's room (and game) over REST: at sign-in and after each `hello`. */
    suspend fun syncRoom() {
        val mark = roomWrites.beginRead()
        val room = api.currentRoom()
        // A create, join or leave overlapped the read: its own answer is newer than this one, so drop this. Checked
        // under the state lock, so no write can apply its answer between the check and this one.
        val held = stateLock.withLock {
            if (!roomWrites.isFresh(mark)) return
            val held = _roomGame.value.room
            val input = when {
                room != null -> RoomGameInput.RoomSnapshot(room)
                held != null -> RoomGameInput.Closed(held.number)
                else -> null
            }
            input?.let { _roomGame.value = reduce(_roomGame.value, it) }
            held
        }
        if (room == null) {
            if (held != null) _notices.tryEmit(Notice.RoomEndedAway)
            return
        }
        if (room.status == RoomStatus.PLAYING) refreshGame(room.number)
    }

    /** Creates a room; the caller becomes owner. */
    suspend fun createRoom(request: CreateRoomRequest): Room =
        changingRoom { api.createRoom(request).also { applyRoom(it) } }

    /** Joins (or idempotently re-joins) a room. */
    suspend fun joinRoom(number: String, password: String?): Room {
        val room = changingRoom { api.joinRoom(number, password).also { applyRoom(it) } }
        if (room.status == RoomStatus.PLAYING) bestEffort { refreshGame(room.number) }
        return room
    }

    /** Leaves the current room (in a running game the seat becomes a bot for good). */
    suspend fun leaveRoom() = changingRoom {
        val number = _roomGame.value.room?.number
        if (number != null) {
            try {
                api.leaveRoom(number)
            } catch (e: ApiException.Server) {
                if (e.code != ErrorCode.NOT_FOUND) throw e
            }
        }
        apply(RoomGameInput.Cleared)
    }

    /** Runs a membership change through [roomWrites], so an overlapping [syncRoom] is dropped. */
    private suspend fun <T> changingRoom(block: suspend () -> T): T = roomWrites.write(block)

    /** Owner: a bot takes the lowest empty seat. */
    suspend fun addBot() = applyHeldRoom(api.addBot(requireRoom()))

    /** Owner: removes the bot in [seat]. */
    suspend fun removeBot(seat: Int) = applyHeldRoom(api.removeBot(requireRoom(), seat))

    /** Owner: starts the game (empty seats become bots) with [turnSeconds] per turn, or the server default. */
    suspend fun startGame(turnSeconds: Int? = null) {
        val room = api.startGame(requireRoom(), turnSeconds)
        applyHeldRoom(room)
        if (room.status == RoomStatus.PLAYING) bestEffort { refreshGame(room.number) }
    }

    // ---- game ----

    /**
     * Submits [action] against the newest known version. On `version_conflict` the game is re-read so the next try
     * uses fresh state, then the error is rethrown for the UI.
     */
    suspend fun act(action: Action) {
        val game = _roomGame.value.game ?: throw IllegalStateException("no game")
        try {
            apply(
                RoomGameInput.GameSnapshot(
                    game.roomNumber,
                    api.act(game.roomNumber, ActionRequest(game.version, action)),
                    monotonicMs(),
                    live = true,
                ),
            )
        } catch (e: ApiException.Server) {
            if (e.code == ErrorCode.VERSION_CONFLICT) bestEffort { refreshGame(game.roomNumber) }
            throw e
        }
    }

    /** Closes the results of the finished game (the room is already gone). */
    suspend fun dismissResults() = apply(RoomGameInput.DismissResults)

    /** The static island topology (`GET /api/v1/island`), fetched once per process: it never changes. */
    suspend fun island(): Island = islandCache ?: islandLock.withLock {
        islandCache ?: api.island().also { islandCache = it }
    }

    private suspend fun refreshGame(number: String) =
        apply(RoomGameInput.GameSnapshot(number, api.game(number), monotonicMs()))

    // ---- realtime ----

    private suspend fun onMessage(message: WsMessage) {
        try {
            when (message) {
                // The connect order brings room.state and game.state next; the REST read covers a room that ended
                // while we were away (no room.state follows then).
                is WsMessage.Hello -> {
                    connectSnapshotDue = true
                    scope.launch { bestEffort { syncRoom() } }
                }
                is WsMessage.RoomState -> apply(RoomGameInput.RoomSnapshot(message.room))
                is WsMessage.GameState -> {
                    _gameReceipts.update { it + 1 }
                    // The first game.state after hello is the connect snapshot: a catch-up, not a live event.
                    val live = !connectSnapshotDue
                    connectSnapshotDue = false
                    val number = _roomGame.value.room?.number ?: return
                    apply(RoomGameInput.GameSnapshot(number, message.state, monotonicMs(), live))
                }
                is WsMessage.RoomClosed -> onRoomClosed(message)
                is WsMessage.Unknown -> Unit
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: RuntimeException) {
            // One push the reducer cannot take must not end realtime; the next push or reconnect heals the state.
            onDropped(e)
        }
    }

    private suspend fun onRoomClosed(message: WsMessage.RoomClosed) {
        val data = message.data
        val held = _roomGame.value.room?.number
        apply(RoomGameInput.Closed(data.number, data.result))
        if (held == data.number) _notices.tryEmit(Notice.RoomClosed(data.number, data.reason, data.result))
        scope.launch { bestEffort { refreshMe() } }
    }

    private suspend fun applyRoom(room: Room) = apply(RoomGameInput.RoomSnapshot(room))

    /**
     * An owner action's answer for [room]: applied only while that room is still held. The server pushes before it
     * answers, so the answer can land after a `room.closed` that followed, and must not revive the closed room.
     */
    private suspend fun applyHeldRoom(room: Room) = stateLock.withLock {
        val current = _roomGame.value
        if (current.room?.number == room.number) _roomGame.value = reduce(current, RoomGameInput.RoomSnapshot(room))
    }

    private suspend fun apply(input: RoomGameInput) = stateLock.withLock {
        _roomGame.value = reduce(_roomGame.value, input)
    }

    private fun requireRoom(): String = _roomGame.value.room?.number ?: throw IllegalStateException("not in a room")

    private companion object {
        const val NOTICE_BUFFER = 8
        const val NANOS_PER_MS = 1_000_000L
    }
}

/** Runs [block], ignoring API failures but never swallowing coroutine cancellation. */
internal suspend fun bestEffort(block: suspend () -> Unit) {
    try {
        block()
    } catch (e: CancellationException) {
        throw e
    } catch (e: ApiException) {
        // Best effort: the caller has another path to the same state (next push, reconnect, retry button).
    }
}

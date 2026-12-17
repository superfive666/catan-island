package io.github.superfive666.catanisland.ui.game

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.superfive666.catanisland.data.CatIslandRepository
import io.github.superfive666.catanisland.data.GameFeed
import io.github.superfive666.catanisland.data.net.Action
import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.ApiException
import io.github.superfive666.catanisland.data.net.ConnectionState
import io.github.superfive666.catanisland.data.net.Discard
import io.github.superfive666.catanisland.data.net.EndTurn
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.MoveRobber
import io.github.superfive666.catanisland.data.net.PlaceRoad
import io.github.superfive666.catanisland.data.net.PlaceSettlement
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.ResourceCounts
import io.github.superfive666.catanisland.data.net.Roll
import io.github.superfive666.catanisland.ui.common.CommandRunner
import io.github.superfive666.catanisland.ui.common.CommandState
import io.github.superfive666.catanisland.ui.game.board.BoardGeometry
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.launch

/** Everything the game screen draws; rebuilt from the latest snapshot on every change. */
data class GameUiState(
    val view: GameView? = null,
    val geometry: BoardGeometry? = null,
    /** The island topology could not be loaded (Retry reloads it). */
    val islandFailed: Boolean = false,
    val table: Table? = null,
    /** The discard being composed, per resource. */
    val discard: Map<Resource, Int> = emptyMap(),
    val clock: ServerClock? = null,
    val flash: Flash? = null,
    /** No `game.state` for [GameViewModel.STALL_AFTER_MS] while one is due: offer Retry / Home. */
    val stalled: Boolean = false,
)

/**
 * The island table for room [number]. Renders purely from the repository's latest `GameView`; the local state is
 * only what the player is composing (a picked target, a discard) and is dropped as soon as a new view no longer
 * allows it. Every command goes to the server as an action; the server's answer (or its push) is the new truth.
 */
class GameViewModel(
    private val repo: CatIslandRepository,
    private val number: String,
    private val stallAfterMs: Long = STALL_AFTER_MS,
    private val monotonicMs: () -> Long = { System.nanoTime() / NANOS_PER_MS },
) : ViewModel() {
    private val runner = CommandRunner(viewModelScope)
    private val selection = MutableStateFlow<Target?>(null)
    private val discard = MutableStateFlow<Map<Resource, Int>>(emptyMap())
    private val geometry = MutableStateFlow<BoardGeometry?>(null)
    private val islandFailed = MutableStateFlow(false)
    private val stalled = MutableStateFlow(false)
    private val retries = MutableStateFlow(0)
    private val feedState = MutableStateFlow(FeedState())

    private val feed = repo.roomGame.map { rg -> rg.game?.takeIf { it.roomNumber == number } }

    /** Busy flag and last error of the player's commands. */
    val command: StateFlow<CommandState> = runner.state

    /** The screen. */
    val state: StateFlow<GameUiState> = combine(
        feedState,
        combine(geometry, islandFailed, ::Pair),
        selection,
        discard,
        stalled,
    ) { fs, (geo, failed), picked, draft, stall ->
        val view = fs.feed?.state?.view
        GameUiState(
            view = view,
            geometry = geo,
            islandFailed = failed,
            table = view?.let { table(it, picked) },
            discard = draft,
            clock = fs.clock,
            flash = fs.flash,
            stalled = stall,
        )
    }.stateIn(viewModelScope, SharingStarted.Eagerly, GameUiState())

    init {
        loadIsland()
        viewModelScope.launch { feed.collect(::onFeed) }
        viewModelScope.launch { watchStall() }
    }

    // ---- board ----

    /** The player tapped [target] on the island (already filtered to legal targets by the board). */
    fun select(target: Target) {
        val view = state.value.view ?: return
        if (table(view, target).selected == target) selection.value = target
    }

    /** Submits the picked setup placement. */
    fun confirmPlacement() {
        val table = state.value.table ?: return
        val action: Action = when (val picked = table.selected) {
            is Target.Vertex -> if (table.pick.actionIs(
                    ActionType.PLACE_SETTLEMENT,
                )
            ) {
                PlaceSettlement(picked.id)
            } else {
                null
            }
            is Target.Edge -> if (table.pick.actionIs(ActionType.PLACE_ROAD)) PlaceRoad(picked.id) else null
            else -> null
        } ?: return
        act(action)
    }

    /** Moves the robber to the picked hex, stealing from [victim] (-1 when the hex has no eligible victim). */
    fun moveRobber(victim: Int) {
        val hex = (state.value.table?.selected as? Target.Hex) ?: return
        act(MoveRobber(hex.id, victim))
    }

    // ---- turn ----

    fun roll() = act(Roll)

    fun endTurn() = act(EndTurn)

    /** Changes the discard draft for [resource] by [delta], within the hand and the required count. */
    fun adjustDiscard(resource: Resource, delta: Int) {
        val ui = state.value
        val hand = ui.view?.let { v -> v.players.firstOrNull { it.seat == v.you }?.resources } ?: return
        val required = ui.table?.discardCount ?: return
        discard.value = adjustedDiscard(discard.value, resource, delta, hand, required)
    }

    /** Submits the discard draft (exactly the required count). */
    fun submitDiscard() {
        val required = state.value.table?.discardCount ?: return
        val draft = discard.value
        if (draft.values.sum() != required) return
        act(Discard(ResourceCounts.of(draft)))
    }

    // ---- room ----

    /** Leaves the game for good (a bot takes the seat). */
    fun leave() = runner.run({ repo.leaveRoom() })

    /** Retry from the stall prompt (or a failed island load): reconnect now and wait another full period. */
    fun retry() {
        stalled.value = false
        retries.value++
        if (geometry.value == null) loadIsland()
        repo.reconnectNow()
    }

    /** Clears the shown error. */
    fun clearError() = runner.clearError()

    private fun act(action: Action) = runner.run({ repo.act(action) }, onSuccess = { selection.value = null })

    // ---- snapshots ----

    private fun onFeed(feed: GameFeed?) {
        val previous = feedState.value.feed
        if (feed == null) {
            feedState.value = FeedState()
            return
        }
        if (previous != null && previous.version == feed.version) return
        val newer = previous != null && feed.version > previous.version
        feedState.value = FeedState(
            feed = feed,
            clock = ServerClock.of(feed.state.serverTime, feed.receivedAtMs),
            flash = if (newer) flashOf(feed.state) ?: feedState.value.flash else null,
        )
        val view = feed.state.view
        if (previous != null && pickOf(previous.state.view) != pickOf(view)) selection.value = null
        if (view.legalActions.none { it.type == ActionType.DISCARD }) discard.value = emptyMap()
    }

    private fun loadIsland() {
        islandFailed.value = false
        viewModelScope.launch {
            try {
                geometry.value = BoardGeometry(repo.island())
            } catch (e: CancellationException) {
                throw e
            } catch (e: ApiException) {
                islandFailed.value = true
            }
        }
    }

    /**
     * WORKPACKAGES wp/android: after [stallAfterMs] without the `game.state` a reconnect (or this screen) waits for,
     * offer Retry / Home. The period starts when the connection drops (not at each reconnect attempt, so a quick
     * backoff cannot keep postponing it) and ends with the next push received.
     */
    private suspend fun watchStall() {
        var awaitingSince: Long? = null
        var lastRetry = 0
        var seenReceipts = repo.gameReceipts.value
        val present = feed.map { it != null }.distinctUntilChanged()
        combine(repo.connection, repo.gameReceipts, present, retries) { c, r, p, t -> StallInput(c, r, p, t) }
            .collectLatest { input ->
                if (input.retries != lastRetry) {
                    lastRetry = input.retries
                    awaitingSince = monotonicMs()
                }
                if (input.receipts != seenReceipts) {
                    seenReceipts = input.receipts
                    awaitingSince = null
                }
                val connected = input.connection is ConnectionState.Connected
                if (!connected && awaitingSince == null) awaitingSince = monotonicMs()
                val since = awaitingSince
                if (since == null && input.present) {
                    stalled.value = false
                    return@collectLatest
                }
                val start = since ?: monotonicMs().also { awaitingSince = it }
                delay((start + stallAfterMs - monotonicMs()).coerceAtLeast(0))
                stalled.value = true
            }
    }

    private data class StallInput(
        val connection: ConnectionState,
        val receipts: Long,
        val present: Boolean,
        val retries: Int,
    )

    private data class FeedState(val feed: GameFeed? = null, val clock: ServerClock? = null, val flash: Flash? = null)

    companion object {
        /** No `game.state` for this long while one is due -> Retry / Home (WORKPACKAGES wp/android). */
        const val STALL_AFTER_MS = 10_000L
        private const val NANOS_PER_MS = 1_000_000L
    }
}

/** The pick of [view] alone (no selection), to tell when the board question changed. */
private fun pickOf(view: GameView): Pick = table(view, null).pick

private fun Pick.actionIs(type: ActionType): Boolean = when (this) {
    is Pick.Vertices -> action == type
    is Pick.Edges -> action == type
    else -> false
}

/** [draft] with [resource] moved by [delta], kept within [hand] and a total of at most [required]. */
fun adjustedDiscard(
    draft: Map<Resource, Int>,
    resource: Resource,
    delta: Int,
    hand: Hand,
    required: Int,
): Map<Resource, Int> {
    val held = hand.count(resource)
    val others = draft.filterKeys { it != resource }.values.sum()
    val next = ((draft[resource] ?: 0) + delta).coerceIn(0, minOf(held, required - others).coerceAtLeast(0))
    return (draft + (resource to next)).filterValues { it > 0 }
}

/** Cards of [resource] in this hand. */
fun Hand.count(resource: Resource): Int = when (resource) {
    Resource.BRICK -> brick
    Resource.LUMBER -> lumber
    Resource.WOOL -> wool
    Resource.GRAIN -> grain
    Resource.ORE -> ore
    Resource.UNKNOWN -> 0
}

package io.github.superfive666.catanisland.ui.game

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.superfive666.catanisland.audio.NoSounds
import io.github.superfive666.catanisland.audio.Sound
import io.github.superfive666.catanisland.audio.Sounds
import io.github.superfive666.catanisland.data.CatIslandRepository
import io.github.superfive666.catanisland.data.GameFeed
import io.github.superfive666.catanisland.data.net.Action
import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.ApiException
import io.github.superfive666.catanisland.data.net.BankTrade
import io.github.superfive666.catanisland.data.net.BuildCity
import io.github.superfive666.catanisland.data.net.BuildRoad
import io.github.superfive666.catanisland.data.net.BuildSettlement
import io.github.superfive666.catanisland.data.net.BuyDevCard
import io.github.superfive666.catanisland.data.net.CancelTrade
import io.github.superfive666.catanisland.data.net.ConfirmTrade
import io.github.superfive666.catanisland.data.net.ConnectionState
import io.github.superfive666.catanisland.data.net.Discard
import io.github.superfive666.catanisland.data.net.EndTurn
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.IslandRules
import io.github.superfive666.catanisland.data.net.MoveRobber
import io.github.superfive666.catanisland.data.net.PendingTrade
import io.github.superfive666.catanisland.data.net.PlaceRoad
import io.github.superfive666.catanisland.data.net.PlaceSettlement
import io.github.superfive666.catanisland.data.net.PlayInvention
import io.github.superfive666.catanisland.data.net.PlayKnight
import io.github.superfive666.catanisland.data.net.PlayMonopoly
import io.github.superfive666.catanisland.data.net.PlayRoadBuilding
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.ResourceCounts
import io.github.superfive666.catanisland.data.net.RespondTrade
import io.github.superfive666.catanisland.data.net.Roll
import io.github.superfive666.catanisland.ui.common.CommandRunner
import io.github.superfive666.catanisland.ui.common.CommandState
import io.github.superfive666.catanisland.ui.game.board.BoardGeometry
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.SharingStarted
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.collectLatest
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.flow.stateIn
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** Everything the game screen draws; rebuilt from the latest snapshot on every change. */
data class GameUiState(
    val view: GameView? = null,
    val geometry: BoardGeometry? = null,
    /** The island's rule constants (costs, limits), loaded with the geometry. */
    val rules: IslandRules? = null,
    /** The island topology could not be loaded (Retry reloads it). */
    val islandFailed: Boolean = false,
    val table: Table? = null,
    /** The discard being composed, per resource. */
    val discard: Map<Resource, Int> = emptyMap(),
    /** The sheet open over the island, only while the view allows it. */
    val sheet: Sheet? = null,
    /** The player trade being composed (offer or counter), from my side. */
    val trade: TradeDraft = TradeDraft(),
    val bank: BankDraft = BankDraft(),
    val monopoly: Resource? = null,
    val invention: List<Resource> = emptyList(),
    val clock: ServerClock? = null,
    val flash: Flash? = null,
    /** The last live roll's production show, while it runs (null once it ends or is skipped). */
    val harvest: Harvest? = null,
    /** No `game.state` for [GameViewModel.STALL_AFTER_MS] while one is due: offer Retry / Home. */
    val stalled: Boolean = false,
)

/**
 * The island table for room [number]. Renders purely from the repository's latest `GameView`; the local state is
 * only what the player is composing ([Composing]) and is dropped as soon as a new view no longer allows it. Every
 * command goes to the server as an action; the server's answer (or its push) is the new truth. A live push also
 * plays its [cuesOf] through [sounds], timed from its arrival like the production show.
 */
class GameViewModel(
    private val repo: CatIslandRepository,
    private val number: String,
    private val stallAfterMs: Long = STALL_AFTER_MS,
    private val monotonicMs: () -> Long = { System.nanoTime() / NANOS_PER_MS },
    private val sounds: Sounds = NoSounds,
) : ViewModel() {
    private val runner = CommandRunner(viewModelScope)
    private val local = MutableStateFlow(Composing())
    private val island = MutableStateFlow<Pair<BoardGeometry, IslandRules>?>(null)
    private val islandFailed = MutableStateFlow(false)
    private val stalled = MutableStateFlow(false)
    private val retries = MutableStateFlow(0)
    private val feedState = MutableStateFlow(FeedState())
    private val harvest = MutableStateFlow<Harvest?>(null)
    private var harvestEnd: Job? = null
    private var harvestNotes: Job? = null

    private val feed = repo.roomGame.map { rg -> rg.game?.takeIf { it.roomNumber == number } }

    /** Busy flag and last error of the player's commands. */
    val command: StateFlow<CommandState> = runner.state

    /** The screen. */
    val state: StateFlow<GameUiState> = combine(
        combine(feedState, harvest, ::Pair),
        island,
        islandFailed,
        local,
        stalled,
    ) { (fs, show), isle, failed, c, stall -> render(fs, show, isle, failed, c, stall) }
        .stateIn(viewModelScope, SharingStarted.Eagerly, GameUiState())

    init {
        loadIsland()
        viewModelScope.launch { feed.collect(::onFeed) }
        viewModelScope.launch { watchStall() }
    }

    // ---- board ----

    /** The player tapped [target] on the island (already filtered to legal targets by the board). */
    fun select(target: Target) {
        val view = now().view ?: return
        if (table(view, target, local.value.tool).selected == target) local.update { it.copy(selection = target) }
    }

    /** Submits the picked placement: a setup piece, a built piece, or a free road. */
    fun confirmPlacement() {
        val table = now().table ?: return
        val action: Action = when (val picked = table.selected) {
            is Target.Vertex -> when (table.pick.action) {
                ActionType.PLACE_SETTLEMENT -> PlaceSettlement(picked.id)
                ActionType.BUILD_SETTLEMENT -> BuildSettlement(picked.id)
                ActionType.BUILD_CITY -> BuildCity(picked.id)
                else -> null
            }
            is Target.Edge -> when (table.pick.action) {
                ActionType.PLACE_ROAD -> PlaceRoad(picked.id)
                ActionType.BUILD_ROAD -> BuildRoad(picked.id)
                else -> null
            }
            else -> null
        } ?: return
        act(action) { it.copy(tool = null) }
    }

    /** Moves the robber to the picked hex, stealing from [victim] (-1 when the hex has no eligible victim). */
    fun moveRobber(victim: Int) {
        val hex = (now().table?.selected as? Target.Hex) ?: return
        act(MoveRobber(hex.id, victim))
    }

    // ---- turn ----

    fun roll() = act(Roll)

    fun endTurn() = act(EndTurn)

    /**
     * Chooses the build menu's [tool] (the same one again, or null, puts it away); the island then shows its spots.
     * A tool the view does not allow is ignored.
     */
    fun chooseTool(tool: BuildTool?) {
        val view = now().view ?: return
        if (tool != null && table(view, null, tool).tool != tool) return
        skipHarvest()
        local.update { it.copy(tool = if (it.tool == tool) null else tool, selection = null, sheet = null) }
    }

    fun buyDevCard() = act(BuyDevCard)

    /** Changes the discard draft for [resource] by [delta], within the hand and the required count. */
    fun adjustDiscard(resource: Resource, delta: Int) {
        val ui = now()
        val hand = ui.view?.myHand ?: return
        val required = ui.table?.discardCount ?: return
        local.update { it.copy(discard = adjustedDiscard(it.discard, resource, delta, hand, required)) }
    }

    /** Submits the discard draft (exactly the required count). */
    fun submitDiscard() {
        val required = now().table?.discardCount ?: return
        val draft = local.value.discard
        if (draft.values.sum() != required) return
        act(Discard(ResourceCounts.of(draft)))
    }

    // ---- sheets ----

    /** Opens [sheet] over the island (closing any other and putting the build tool away); ends a production show. */
    fun openSheet(sheet: Sheet) {
        skipHarvest()
        local.update { c ->
            val trade = when (sheet) {
                Sheet.COUNTER -> now().view?.pendingTrade?.let(TradeDraft::answering) ?: TradeDraft()
                Sheet.OFFER -> if (c.sheet == Sheet.OFFER) c.trade else TradeDraft()
                else -> c.trade
            }
            c.copy(
                sheet = sheet,
                tool = null,
                selection = null,
                trade = trade,
                monopoly = null,
                invention = emptyList(),
            )
        }
    }

    fun closeSheet() = local.update { it.copy(sheet = null) }

    // ---- bank ----

    fun pickBankGive(resource: Resource) = local.update { it.copy(bank = it.bank.copy(give = resource)) }

    fun pickBankGet(resource: Resource) = local.update { it.copy(bank = it.bank.copy(get = resource)) }

    /** One bank trade at my rate; the choice stays, so each tap trades once more. */
    fun bankTrade() {
        val ui = now()
        val view = ui.view ?: return
        val geometry = ui.geometry ?: return
        val draft = ui.bank
        if (!bankReady(view, draft, bankRates(view, geometry.portCorners))) return
        act(BankTrade(draft.give!!, draft.get!!))
    }

    // ---- player trades ----

    /** Changes the trade draft (offer or counter) for [resource] on [side] by [delta]. */
    fun adjustTrade(side: Side, resource: Resource, delta: Int) {
        val hand = now().view?.myHand ?: return
        local.update { it.copy(trade = adjustedTrade(it.trade, side, resource, delta, hand)) }
    }

    /** Sends the composed offer to every other seat. */
    fun proposeTrade() {
        val ui = now()
        val hand = ui.view?.myHand ?: return
        if (ui.sheet != Sheet.OFFER || !ui.trade.ready(hand)) return
        act(ui.trade.proposal()) { it.copy(sheet = null, trade = TradeDraft()) }
    }

    /** Takes [seat]'s accept or counter (only seats `legal_actions[confirm_trade]` lists). */
    fun confirmTrade(seat: Int) {
        if (seat !in now().table?.confirmable.orEmpty()) return
        act(ConfirmTrade(seat))
    }

    fun cancelTrade() = act(CancelTrade)

    fun acceptOffer() = respond(RespondTrade.Accept)

    fun rejectOffer() = respond(RespondTrade.Reject)

    /** Answers the open offer with the composed counter. */
    fun submitCounter() {
        val ui = now()
        val hand = ui.view?.myHand ?: return
        if (ui.sheet != Sheet.COUNTER || !ui.trade.ready(hand)) return
        respond(ui.trade.counter())
    }

    private fun respond(answer: RespondTrade) {
        if (now().table?.mode != Mode.RESPONDING) return
        act(answer) { it.copy(sheet = null) }
    }

    // ---- development cards ----

    fun playKnight() = act(PlayKnight) { it.copy(sheet = null) }

    fun playRoadBuilding() = act(PlayRoadBuilding) { it.copy(sheet = null) }

    fun pickMonopoly(resource: Resource) = local.update { it.copy(monopoly = resource) }

    fun playMonopoly() {
        val resource = local.value.monopoly ?: return
        act(PlayMonopoly(resource)) { it.copy(sheet = null, monopoly = null) }
    }

    /** Adds [resource] to the invention's two picks (the same one twice is allowed). */
    fun pickInvention(resource: Resource) {
        val supply = now().view?.supply ?: return
        local.update { it.copy(invention = inventionPicks(it.invention, resource, supply)) }
    }

    fun playInvention() {
        val picks = local.value.invention
        if (picks.size != 2) return
        act(PlayInvention(picks[0], picks[1])) { it.copy(sheet = null, invention = emptyList()) }
    }

    // ---- room ----

    /** Leaves the game for good (a bot takes the seat). */
    fun leave() = runner.run({ repo.leaveRoom() })

    /** Retry from the stall prompt (or a failed island load): reconnect now and wait another full period. */
    fun retry() {
        stalled.value = false
        retries.value++
        if (island.value == null) loadIsland()
        repo.reconnectNow()
    }

    /** Ends the production show now (a tap on it, or the player moving on); the table was never locked by it. */
    fun skipHarvest() {
        harvestEnd?.cancel()
        harvestNotes?.cancel()
        harvest.value = null
    }

    /** Clears the shown error. */
    fun clearError() = runner.clearError()

    /**
     * Sends [action]; once the server accepts it, [after] tidies what the player was composing and the pick the
     * action used is dropped. The server pushes the new state before it answers, so the player may already have
     * picked the next spot from that push: a pick made since sending survives the answer, with its build tool.
     */
    private fun act(action: Action, after: (Composing) -> Composing = { it }) {
        val sent = local.value.selection
        runner.run({ repo.act(action) }, onSuccess = {
            local.update { c ->
                val newer = c.selection?.takeIf { it != sent }
                if (newer != null) after(c).copy(selection = newer, tool = c.tool) else after(c).copy(selection = null)
            }
        })
    }

    // ---- rendering ----

    /**
     * The screen as of this instant, from the sources themselves. Commands validate against it rather than
     * [state], which is derived asynchronously and may still show the moment before a local change.
     */
    private fun now(): GameUiState =
        render(feedState.value, harvest.value, island.value, islandFailed.value, local.value, stalled.value)

    private fun render(
        fs: FeedState,
        show: Harvest?,
        isle: Pair<BoardGeometry, IslandRules>?,
        failed: Boolean,
        c: Composing,
        stall: Boolean,
    ): GameUiState {
        val view = fs.feed?.state?.view
        val table = view?.let { table(it, c.selection, c.tool) }
        return GameUiState(
            view = view,
            geometry = isle?.first,
            rules = isle?.second,
            islandFailed = failed,
            table = table,
            discard = c.discard,
            sheet = if (view != null && table != null) sheetAllowed(view, table.mode, c.sheet) else null,
            trade = c.trade,
            bank = c.bank,
            monopoly = c.monopoly,
            invention = c.invention,
            clock = fs.clock,
            flash = fs.flash,
            harvest = show,
            stalled = stall,
        )
    }

    // ---- snapshots ----

    private fun onFeed(feed: GameFeed?) {
        val previous = feedState.value.feed
        if (feed == null) {
            // The closing room took the game with it; its last push, if missed, is the finished game's (game over).
            repo.roomGame.value.finished?.feed?.takeIf { it.roomNumber == number }?.let { cueLive(previous, it, null) }
            feedState.value = FeedState()
            skipHarvest()
            return
        }
        if (previous != null && previous.version == feed.version) return
        val show = stagedHarvest(previous, feed, monotonicMs())
        show?.let(::stage)
        cueLive(previous, feed, show)
        val newer = previous != null && feed.version > previous.version
        feedState.value = FeedState(
            feed = feed,
            clock = ServerClock.of(feed.state.serverTime, feed.receivedAtMs),
            flash = if (newer) flashOf(feed.state) ?: feedState.value.flash else null,
        )
        val view = feed.state.view
        local.update { c ->
            val pickChanged = previous != null &&
                table(previous.state.view, null, c.tool).pick != table(view, null, c.tool).pick
            // A new offer (or none) invalidates a counter composed against the old one.
            val offerChanged = previous?.state?.view?.pendingTrade?.sameOffer(view) == false
            c.copy(
                selection = if (pickChanged) null else c.selection,
                discard = if (view.can(ActionType.DISCARD)) c.discard else emptyMap(),
                trade = if (c.sheet == Sheet.COUNTER && offerChanged) TradeDraft() else c.trade,
            )
        }
    }

    /**
     * Shows [show] until its time is up (anchored to the push's arrival, plus the slack a stalled screen may need to
     * finish drawing it), replacing any show still running.
     */
    private fun stage(show: Harvest) {
        harvestEnd?.cancel()
        harvest.value = show
        harvestEnd = viewModelScope.launch {
            delay(show.lastsMs(monotonicMs()))
            if (harvest.value?.version == show.version) harvest.value = null
        }
    }

    /** Plays [feed]'s sounds if it is a newer live push than [previous] (the same gate as the production show). */
    private fun cueLive(previous: GameFeed?, feed: GameFeed, show: Harvest?) {
        if (previous == null || !feed.live || feed.version <= previous.version) return
        val (notes, others) = cuesOf(feed.state, show).partition { it.sound == Sound.HARVEST }
        others.forEach { cue -> viewModelScope.launch { playAt(cue, feed.receivedAtMs) } }
        if (notes.isNotEmpty()) {
            harvestNotes?.cancel()
            // Skipping the show (or the next roll) silences the notes not yet dealt.
            harvestNotes = viewModelScope.launch { notes.forEach { playAt(it, feed.receivedAtMs) } }
        }
    }

    /** Plays [cue] on time from [receivedAtMs]; one already overdue by [CUE_LATE_MS] is dropped, not played late. */
    private suspend fun playAt(cue: Cue, receivedAtMs: Long) {
        val wait = receivedAtMs + cue.atMs - monotonicMs()
        if (wait < -CUE_LATE_MS) return
        delay(wait.coerceAtLeast(0))
        sounds.play(cue.sound, cue.rate)
    }

    private fun loadIsland() {
        islandFailed.value = false
        viewModelScope.launch {
            try {
                val loaded = repo.island()
                island.value = BoardGeometry(loaded) to loaded.rules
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

        /** A sound this late no longer matches what the table shows. */
        const val CUE_LATE_MS = 500L
        private const val NANOS_PER_MS = 1_000_000L
    }
}

/** True if [view] still holds this same offer (same proposer and terms). */
private fun PendingTrade.sameOffer(view: GameView): Boolean =
    view.pendingTrade?.let { it.fromSeat == fromSeat && it.give == give && it.get == get } == true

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

package io.github.superfive666.catanisland.data.net

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

// Game models mirroring contracts/openapi.yaml 1.0.0 (game schemas as marshalled by backend/internal/game and
// backend/internal/wire). Clients render from GameView only; events are animation hooks. Every view is complete
// (docs/ARCHITECTURE.md §6.3): pending_trade, timer and legal_actions are required, null / null / [] when idle.

// ---- shared value types -----------------------------------------------------------------------------------------

/** `Resource`, in canonical order. */
@Serializable(with = ResourceSerializer::class)
enum class Resource(override val wire: String) : WireEnum {
    BRICK("brick"),
    LUMBER("lumber"),
    WOOL("wool"),
    GRAIN("grain"),
    ORE("ore"),
    UNKNOWN(""),
}

object ResourceSerializer : TolerantEnumSerializer<Resource>("Resource", Resource.entries, Resource.UNKNOWN)

/** `Terrain`. */
@Serializable(with = TerrainSerializer::class)
enum class Terrain(override val wire: String) : WireEnum {
    HILLS("hills"),
    FOREST("forest"),
    PASTURE("pasture"),
    FIELDS("fields"),
    MOUNTAINS("mountains"),
    DESERT("desert"),
    UNKNOWN(""),
}

object TerrainSerializer : TolerantEnumSerializer<Terrain>("Terrain", Terrain.entries, Terrain.UNKNOWN)

/** `PortType`. */
@Serializable(with = PortTypeSerializer::class)
enum class PortType(override val wire: String) : WireEnum {
    GENERIC("generic"),
    BRICK("brick"),
    LUMBER("lumber"),
    WOOL("wool"),
    GRAIN("grain"),
    ORE("ore"),
    UNKNOWN(""),
}

object PortTypeSerializer : TolerantEnumSerializer<PortType>("PortType", PortType.entries, PortType.UNKNOWN)

/** `DevCard`. */
@Serializable(with = DevCardSerializer::class)
enum class DevCard(override val wire: String) : WireEnum {
    KNIGHT("knight"),
    VICTORY_POINT("victory_point"),
    ROAD_BUILDING("road_building"),
    INVENTION("invention"),
    MONOPOLY("monopoly"),
    UNKNOWN(""),
}

object DevCardSerializer : TolerantEnumSerializer<DevCard>("DevCard", DevCard.entries, DevCard.UNKNOWN)

/** `Phase`: the engine state machine of GAME-RULES §3. */
@Serializable(with = PhaseSerializer::class)
enum class Phase(override val wire: String) : WireEnum {
    SETUP_SETTLEMENT("setup_settlement"),
    SETUP_ROAD("setup_road"),
    PRE_ROLL("pre_roll"),
    DISCARD("discard"),
    MOVE_ROBBER("move_robber"),
    ROAD_BUILDING("road_building"),
    MAIN("main"),
    GAME_OVER("game_over"),
    UNKNOWN(""),
}

object PhaseSerializer : TolerantEnumSerializer<Phase>("Phase", Phase.entries, Phase.UNKNOWN)

/** `ActionType`, as listed in `legal_actions`. */
@Serializable(with = ActionTypeSerializer::class)
enum class ActionType(override val wire: String) : WireEnum {
    PLACE_SETTLEMENT("place_settlement"),
    PLACE_ROAD("place_road"),
    ROLL("roll"),
    DISCARD("discard"),
    MOVE_ROBBER("move_robber"),
    BUILD_ROAD("build_road"),
    BUILD_SETTLEMENT("build_settlement"),
    BUILD_CITY("build_city"),
    BUY_DEV_CARD("buy_dev_card"),
    PLAY_KNIGHT("play_knight"),
    PLAY_MONOPOLY("play_monopoly"),
    PLAY_ROAD_BUILDING("play_road_building"),
    PLAY_INVENTION("play_invention"),
    BANK_TRADE("bank_trade"),
    PROPOSE_TRADE("propose_trade"),
    RESPOND_TRADE("respond_trade"),
    CONFIRM_TRADE("confirm_trade"),
    CANCEL_TRADE("cancel_trade"),
    END_TURN("end_turn"),
    UNKNOWN(""),
}

object ActionTypeSerializer : TolerantEnumSerializer<ActionType>("ActionType", ActionType.entries, ActionType.UNKNOWN)

/**
 * `ResourceCounts`: only the resources that move; a listed count is 1-19 (a listed zero is invalid). Absent
 * resources are null and omitted on the wire. [isValid] checks a value before it is sent.
 */
@Serializable
data class ResourceCounts(
    val brick: Int? = null,
    val lumber: Int? = null,
    val wool: Int? = null,
    val grain: Int? = null,
    val ore: Int? = null,
) {
    /** Listed counts by resource, in canonical order. */
    fun entries(): List<Pair<Resource, Int>> = listOf(
        Resource.BRICK to brick,
        Resource.LUMBER to lumber,
        Resource.WOOL to wool,
        Resource.GRAIN to grain,
        Resource.ORE to ore,
    ).mapNotNull { (r, n) -> n?.let { r to it } }

    /** At least one resource listed, every listed count 1-19. */
    fun isValid(): Boolean = entries().isNotEmpty() && entries().all { (_, n) -> n in 1..MAX_COUNT }

    companion object {
        /** Largest count a single resource can have (supply per resource). */
        const val MAX_COUNT = 19

        /** Builds counts from [counts], dropping zeros. */
        fun of(counts: Map<Resource, Int>): ResourceCounts {
            fun at(r: Resource) = counts[r]?.takeIf { it != 0 }
            return ResourceCounts(
                brick = at(Resource.BRICK),
                lumber = at(Resource.LUMBER),
                wool = at(Resource.WOOL),
                grain = at(Resource.GRAIN),
                ore = at(Resource.ORE),
            )
        }
    }
}

/** `Hand`: every resource listed (a hand or the supply). */
@Serializable
data class Hand(val brick: Int, val lumber: Int, val wool: Int, val grain: Int, val ore: Int) {
    /** Total cards. */
    val total: Int get() = brick + lumber + wool + grain + ore
}

/** `TradeRates`: bank_trade cards given per card received, per resource. */
@Serializable
data class TradeRates(val brick: Int, val lumber: Int, val wool: Int, val grain: Int, val ore: Int)

// ---- view (server -> client) ------------------------------------------------------------------------------------

/** `GameView`: one seat's complete view. Optional fields are absent when they do not apply. */
@Serializable
data class GameView(
    val version: Int,
    val you: Int,
    val phase: Phase,
    val round: Int,
    @SerialName("max_rounds") val maxRounds: Int,
    @SerialName("current_seat") val currentSeat: Int,
    @SerialName("turn_order") val turnOrder: List<Int>,
    val board: BoardState,
    val players: List<PlayerView>,
    val supply: Hand,
    @SerialName("dev_deck_size") val devDeckSize: Int,
    @SerialName("last_dice") val lastDice: List<Int>? = null,
    @SerialName("discard_pending") val discardPending: List<Int>? = null,
    @SerialName("free_roads") val freeRoads: Int? = null,
    @SerialName("longest_route_seat") val longestRouteSeat: Int? = null,
    @SerialName("largest_army_seat") val largestArmySeat: Int? = null,
    @SerialName("winner_seat") val winnerSeat: Int? = null,
    /** This game's turn clock in seconds (contract 1.1.0); null from an older server. */
    @SerialName("turn_seconds") val turnSeconds: Int? = null,
    /** Required, null when no offer is open. */
    @SerialName("pending_trade") val pendingTrade: PendingTrade?,
    /** Required, null when no clock runs. */
    val timer: Timer?,
    /** Required, empty when `you` may do nothing. */
    @SerialName("legal_actions") val legalActions: List<LegalAction>,
)

/** `BoardState`: this game's layout and every piece. */
@Serializable
data class BoardState(
    val terrain: List<Terrain>,
    /** Number token per hex id; 0 on the desert. */
    val tokens: List<Int>,
    val ports: List<PortType>,
    @SerialName("robber_hex") val robberHex: Int,
    val buildings: List<Building>,
    val roads: List<RoadPiece>,
)

/** `BoardState.buildings[].kind`. */
@Serializable(with = BuildingKindSerializer::class)
enum class BuildingKind(override val wire: String) : WireEnum {
    SETTLEMENT("settlement"),
    CITY("city"),
    UNKNOWN(""),
}

object BuildingKindSerializer :
    TolerantEnumSerializer<BuildingKind>("BuildingKind", BuildingKind.entries, BuildingKind.UNKNOWN)

/** `BoardState.buildings[]`. */
@Serializable
data class Building(val vertex: Int, val seat: Int, val kind: BuildingKind)

/** `BoardState.roads[]`. */
@Serializable
data class RoadPiece(val edge: Int, val seat: Int)

/** `PlayerView.kind`. */
@Serializable(with = PlayerKindSerializer::class)
enum class PlayerKind(override val wire: String) : WireEnum {
    HUMAN("human"),
    BOT("bot"),
    UNKNOWN(""),
}

object PlayerKindSerializer : TolerantEnumSerializer<PlayerKind>("PlayerKind", PlayerKind.entries, PlayerKind.UNKNOWN)

/** `PlayerView`: [resources], [devCards] and [vp] are present for `you` (and every seat at game over) only. */
@Serializable
data class PlayerView(
    val seat: Int,
    val name: String,
    val kind: PlayerKind,
    @SerialName("auto_played") val autoPlayed: Boolean,
    @SerialName("resource_count") val resourceCount: Int,
    val resources: Hand? = null,
    @SerialName("dev_card_count") val devCardCount: Int,
    @SerialName("dev_cards") val devCards: List<HeldDevCard>? = null,
    @SerialName("knights_played") val knightsPlayed: Int,
    @SerialName("public_vp") val publicVp: Int,
    val vp: Int? = null,
    @SerialName("route_length") val routeLength: Int,
    @SerialName("pieces_left") val piecesLeft: Pieces,
)

/** `PlayerView.dev_cards[]`. */
@Serializable
data class HeldDevCard(val card: DevCard, @SerialName("bought_this_turn") val boughtThisTurn: Boolean)

/** `PendingTrade.responses[].response`. */
@Serializable(with = ReplyStateSerializer::class)
enum class ReplyState(override val wire: String) : WireEnum {
    PENDING("pending"),
    ACCEPT("accept"),
    REJECT("reject"),
    COUNTER("counter"),
    UNKNOWN(""),
}

object ReplyStateSerializer : TolerantEnumSerializer<ReplyState>("ReplyState", ReplyState.entries, ReplyState.UNKNOWN)

/** `PendingTrade`: the open offer; [give]/[get] are the proposer's sides (a counter's terms too). */
@Serializable
data class PendingTrade(
    @SerialName("from_seat") val fromSeat: Int,
    val give: ResourceCounts,
    val get: ResourceCounts,
    val responses: List<TradeReply>,
)

/** `PendingTrade.responses[]`. */
@Serializable
data class TradeReply(
    val seat: Int,
    val response: ReplyState,
    val give: ResourceCounts? = null,
    val get: ResourceCounts? = null,
    @SerialName("responses_used") val responsesUsed: Int,
)

/** `Timer.kind`. */
@Serializable(with = TimerKindSerializer::class)
enum class TimerKind(override val wire: String) : WireEnum {
    SETUP("setup"),
    TURN("turn"),
    DISCARD("discard"),
    ROBBER("robber"),
    TRADE_RESPONSE("trade_response"),
    TRADE_CONFIRM("trade_confirm"),
    UNKNOWN(""),
}

object TimerKindSerializer : TolerantEnumSerializer<TimerKind>("TimerKind", TimerKind.entries, TimerKind.UNKNOWN)

/** `Timer`: count down to [deadlineAt] against `WsGameState.server_time` (RFC 3339 strings). */
@Serializable
data class Timer(
    val kind: TimerKind,
    val seats: List<Int>,
    @SerialName("deadline_at") val deadlineAt: String,
    @SerialName("turn_cap_at") val turnCapAt: String? = null,
)

/** `LegalAction`: one action type `you` may submit now, with the engine's legal targets. */
@Serializable
data class LegalAction(
    val type: ActionType,
    val vertices: List<Int>? = null,
    val edges: List<Int>? = null,
    @SerialName("robber_targets") val robberTargets: List<RobberTarget>? = null,
    val seats: List<Int>? = null,
    @SerialName("discard_count") val discardCount: Int? = null,
    @SerialName("trade_rates") val tradeRates: TradeRates? = null,
)

/** `LegalAction.robber_targets[]`; empty [victims] means the move names victim -1. */
@Serializable
data class RobberTarget(val hex: Int, val victims: List<Int>)

// ---- events (server -> client, animation hooks only) ------------------------------------------------------------

/** `GameEvent.type`; types added after 1.0.0 decode to [UNKNOWN] and are ignored. */
@Serializable(with = EventTypeSerializer::class)
enum class EventType(override val wire: String) : WireEnum {
    ROAD_BUILDING_PLAYED("road_building_played"),
    TRADE_CANCELLED("trade_cancelled"),
    AUTO_PLAYED("auto_played"),
    SETTLEMENT_PLACED("settlement_placed"),
    SETTLEMENT_BUILT("settlement_built"),
    CITY_BUILT("city_built"),
    ROAD_PLACED("road_placed"),
    ROAD_BUILT("road_built"),
    SETUP_RESOURCES("setup_resources"),
    DISCARDED("discarded"),
    INVENTION_PLAYED("invention_played"),
    TRADE_PROPOSED("trade_proposed"),
    DICE_ROLLED("dice_rolled"),
    PRODUCED("produced"),
    ROBBER_MOVED("robber_moved"),
    STOLEN("stolen"),
    DEV_CARD_BOUGHT("dev_card_bought"),
    KNIGHT_PLAYED("knight_played"),
    LARGEST_ARMY_CHANGED("largest_army_changed"),
    TURN_STARTED("turn_started"),
    LONGEST_ROUTE_CHANGED("longest_route_changed"),
    MONOPOLY_PLAYED("monopoly_played"),
    BANK_TRADED("bank_traded"),
    TRADE_RESPONDED("trade_responded"),
    TRADE_CONFIRMED("trade_confirmed"),
    TRADE_CLOSED("trade_closed"),
    GAME_OVER("game_over"),
    GAME_STARTED("game_started"),
    UNKNOWN(""),
}

object EventTypeSerializer : TolerantEnumSerializer<EventType>("EventType", EventType.entries, EventType.UNKNOWN)

/**
 * `GameEvent`, flattened: the union of every variant's fields, each present only where the variant has it. Events
 * never drive state (the view does), so the client reads them leniently and never validates their invariants.
 */
@Serializable
data class GameEvent(
    val type: EventType,
    val seat: Int? = null,
    @SerialName("to_seat") val toSeat: Int? = null,
    val vertex: Int? = null,
    val edge: Int? = null,
    val hex: Int? = null,
    val cards: ResourceCounts? = null,
    val dice: List<Int>? = null,
    val resource: Resource? = null,
    val count: Int? = null,
    /** Variant-specific: a shortage, a trade response, `all_rejected`, or a `GameEndReason`. */
    val reason: String? = null,
    val card: DevCard? = null,
)

// ---- realtime payloads ------------------------------------------------------------------------------------------

/** `WsGameState`: data of `game.state`, body of `GET …/game` and of an applied action. */
@Serializable
data class WsGameState(
    val version: Int,
    @SerialName("server_time") val serverTime: String,
    val view: GameView,
    val events: List<GameEvent>,
)

/** `WsHello`: first message on every connection. */
@Serializable
data class WsHello(@SerialName("user_id") val userId: Long, @SerialName("server_time") val serverTime: String)

/** `WsRoomClosed.reason`. */
@Serializable(with = CloseReasonSerializer::class)
enum class CloseReason(override val wire: String) : WireEnum {
    OWNER_LEFT("owner_left"),
    IDLE("idle"),
    FINISHED("finished"),
    ABANDONED("abandoned"),
    QUARANTINED("quarantined"),
    UNKNOWN(""),
}

object CloseReasonSerializer : TolerantEnumSerializer<CloseReason>(
    "CloseReason",
    CloseReason.entries,
    CloseReason.UNKNOWN,
)

/** `GameEndReason`. */
@Serializable(with = GameEndReasonSerializer::class)
enum class GameEndReason(override val wire: String) : WireEnum {
    VICTORY("victory"),
    ROUND_LIMIT("round_limit"),
    UNKNOWN(""),
}

object GameEndReasonSerializer :
    TolerantEnumSerializer<GameEndReason>("GameEndReason", GameEndReason.entries, GameEndReason.UNKNOWN)

/** `GameResult`: present on `room.closed` with reason finished only. */
@Serializable
data class GameResult(@SerialName("winner_seat") val winnerSeat: Int, val reason: GameEndReason)

/** `WsRoomClosed`: the room ended; the client returns home. */
@Serializable
data class WsRoomClosed(val number: String, val reason: CloseReason, val result: GameResult? = null)

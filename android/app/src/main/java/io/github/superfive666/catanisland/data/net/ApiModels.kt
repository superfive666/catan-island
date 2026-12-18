package io.github.superfive666.catanisland.data.net

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

// REST models mirroring contracts/openapi.yaml 1.0.0 (auth, profile, rooms, app, island, errors). Field names come
// from @SerialName; a property without a default is required by the contract, one defaulting to null is optional.

// ---- errors -----------------------------------------------------------------------------------------------------

/** `ErrorCode`. Engine-only codes (`invalid_dice`, …) are answered 500 `internal`, so they decode to [UNKNOWN]. */
@Serializable(with = ErrorCodeSerializer::class)
enum class ErrorCode(override val wire: String) : WireEnum {
    INVALID_ARGUMENT("invalid_argument"),
    UNAUTHENTICATED("unauthenticated"),
    FORBIDDEN("forbidden"),
    WRONG_PASSWORD("wrong_password"),
    NOT_YOUR_TURN("not_your_turn"),
    NOT_FOUND("not_found"),
    ALREADY_IN_ROOM("already_in_room"),
    ROOM_FULL("room_full"),
    ROOM_NOT_OPEN("room_not_open"),
    VERSION_CONFLICT("version_conflict"),
    ILLEGAL_ACTION("illegal_action"),
    INVALID_PLACEMENT("invalid_placement"),
    INSUFFICIENT_RESOURCES("insufficient_resources"),
    SUPPLY_EMPTY("supply_empty"),
    NO_PIECES("no_pieces"),
    DECK_EMPTY("deck_empty"),
    DEV_LIMIT("dev_limit"),
    INVALID_DISCARD("invalid_discard"),
    INVALID_ROBBER_HEX("invalid_robber_hex"),
    INVALID_VICTIM("invalid_victim"),
    INVALID_TRADE("invalid_trade"),
    TRADE_LIMIT("trade_limit"),
    RATE_LIMITED("rate_limited"),
    INTERNAL("internal"),
    UNAVAILABLE("unavailable"),
    UNKNOWN(""),
}

object ErrorCodeSerializer : TolerantEnumSerializer<ErrorCode>("ErrorCode", ErrorCode.entries, ErrorCode.UNKNOWN)

/** `Error`: the body of every non-2xx answer. */
@Serializable
data class ErrorBody(val error: ErrorDetail)

/** `Error.error`. The message is for logs only; the UI maps [code] to its own text. */
@Serializable
data class ErrorDetail(val code: ErrorCode, val message: String)

// ---- auth & profile ---------------------------------------------------------------------------------------------

/** `AuthConfig`: which login options the server offers. */
@Serializable
data class AuthConfig(
    /** Empty when Google login is not configured. */
    @SerialName("google_client_id") val googleClientId: String,
    @SerialName("dev_login_enabled") val devLoginEnabled: Boolean,
)

/** Body of `POST /api/v1/auth/google`. */
@Serializable
data class GoogleLoginRequest(@SerialName("id_token") val idToken: String) {
    override fun toString(): String = "GoogleLoginRequest(id_token=<redacted>)"
}

/** Body of `POST /api/v1/auth/dev`. */
@Serializable
data class DevLoginRequest(val username: String)

/** `Session`. [toString] never prints the token. */
@Serializable
data class Session(val token: String, @SerialName("expires_at") val expiresAt: String, val user: User) {
    override fun toString(): String = "Session(token=<redacted>, expiresAt=$expiresAt, user=$user)"
}

/** `Gender`. */
@Serializable(with = GenderSerializer::class)
enum class Gender(override val wire: String) : WireEnum {
    UNSPECIFIED("unspecified"),
    MALE("male"),
    FEMALE("female"),
    OTHER("other"),
    UNKNOWN(""),
}

object GenderSerializer : TolerantEnumSerializer<Gender>("Gender", Gender.entries, Gender.UNKNOWN)

/** `User`: the caller's profile and record. */
@Serializable
data class User(val id: Long, val nickname: String, val gender: Gender, val stats: UserStats)

/** `UserStats`. */
@Serializable
data class UserStats(@SerialName("games_played") val gamesPlayed: Int, val wins: Int, val losses: Int)

/** `ProfileUpdate` (at least one field). */
@Serializable
data class ProfileUpdate(val nickname: String? = null, val gender: Gender? = null)

// ---- rooms ------------------------------------------------------------------------------------------------------

/** `RoomStatus`. */
@Serializable(with = RoomStatusSerializer::class)
enum class RoomStatus(override val wire: String) : WireEnum {
    OPEN("open"),
    PLAYING("playing"),
    FINISHED("finished"),
    CLOSED("closed"),
    UNKNOWN(""),
}

object RoomStatusSerializer : TolerantEnumSerializer<RoomStatus>("RoomStatus", RoomStatus.entries, RoomStatus.UNKNOWN)

/** `Seat.kind`. */
@Serializable(with = SeatKindSerializer::class)
enum class SeatKind(override val wire: String) : WireEnum {
    EMPTY("empty"),
    HUMAN("human"),
    BOT("bot"),
    UNKNOWN(""),
}

object SeatKindSerializer : TolerantEnumSerializer<SeatKind>("SeatKind", SeatKind.entries, SeatKind.UNKNOWN)

/** `CreateRoomRequest`; null fields are omitted so the server applies its defaults (4 players, 60 rounds). */
@Serializable
data class CreateRoomRequest(
    val password: String? = null,
    @SerialName("max_players") val maxPlayers: Int? = null,
    @SerialName("max_rounds") val maxRounds: Int? = null,
) {
    override fun toString(): String = "CreateRoomRequest(password=${if (password == null) "none" else "<redacted>"}, " +
        "maxPlayers=$maxPlayers, maxRounds=$maxRounds)"
}

/** Body of `POST /api/v1/rooms/{number}/join`. */
@Serializable
data class JoinRoomRequest(val password: String? = null) {
    override fun toString(): String = "JoinRoomRequest(password=${if (password == null) "none" else "<redacted>"})"
}

/** Body of `POST /api/v1/rooms/{number}/start` (`StartGameRequest`); null keeps the server's default turn clock. */
@Serializable
data class StartGameRequest(@SerialName("turn_seconds") val turnSeconds: Int? = null)

/** `Room`. */
@Serializable
data class Room(
    val number: String,
    val status: RoomStatus,
    @SerialName("owner_id") val ownerId: Long,
    @SerialName("has_password") val hasPassword: Boolean,
    @SerialName("max_players") val maxPlayers: Int,
    @SerialName("max_rounds") val maxRounds: Int,
    /** The game's turn clock in seconds; null while the room is open (the host picks it at start). */
    @SerialName("turn_seconds") val turnSeconds: Int? = null,
    val seats: List<Seat>,
)

/** `Seat`: one entry per seat index 0..max_players-1. */
@Serializable
data class Seat(
    val seat: Int,
    val kind: SeatKind,
    @SerialName("user_id") val userId: Long? = null,
    /** Human nickname or bot name; rendered as plain text only. */
    val nickname: String? = null,
    /** Humans only: WebSocket currently connected. */
    val connected: Boolean? = null,
)

// ---- app --------------------------------------------------------------------------------------------------------

/** `AppRelease`: metadata of the downloadable APK. */
@Serializable
data class AppRelease(
    @SerialName("version_name") val versionName: String,
    @SerialName("version_code") val versionCode: Int,
    val sha256: String,
    @SerialName("size_bytes") val sizeBytes: Long,
    val url: String,
)

// ---- island (static) --------------------------------------------------------------------------------------------

/** `Island` (= contracts/island.json): the topology every id in a game indexes, plus the rule constants. */
@Serializable
data class Island(
    val version: Int,
    val source: String,
    val geometry: String,
    val rules: IslandRules,
    val hexes: List<IslandHex>,
    val vertices: List<IslandVertex>,
    val edges: List<IslandEdge>,
    @SerialName("port_slots") val portSlots: List<PortSlot>,
)

/** `Island.hexes[]`: axial coordinates and integer centre, corners N..NW and sides N-NE..NW-N. */
@Serializable
data class IslandHex(
    val id: Int,
    val q: Int,
    val r: Int,
    val x: Int,
    val y: Int,
    val vertices: List<Int>,
    val edges: List<Int>,
)

/** `Island.vertices[]`. */
@Serializable
data class IslandVertex(
    val id: Int,
    val x: Int,
    val y: Int,
    val vertices: List<Int>,
    val edges: List<Int>,
    val hexes: List<Int>,
)

/** `Island.edges[]`. */
@Serializable
data class IslandEdge(val id: Int, val vertices: List<Int>, val hexes: List<Int>, val coastal: Boolean)

/** `Island.port_slots[]`. */
@Serializable
data class PortSlot(val id: Int, val edge: Int, val hex: Int, val side: Int)

/** `IslandRules`: the rule constants of GAME-RULES §1-§10 (display only; the server enforces them). */
@Serializable
data class IslandRules(
    val players: IntRange2,
    @SerialName("max_rounds") val maxRounds: RoundsRule,
    @SerialName("victory_points") val victoryPoints: Int,
    val resources: List<Resource>,
    val terrains: List<TerrainCount>,
    @SerialName("number_tokens") val numberTokens: List<Int>,
    @SerialName("red_numbers") val redNumbers: List<Int>,
    val ports: List<PortRule>,
    @SerialName("default_trade_rate") val defaultTradeRate: Int,
    @SerialName("supply_per_resource") val supplyPerResource: Int,
    val pieces: Pieces,
    @SerialName("development_deck") val developmentDeck: List<DevCardCount>,
    val costs: Costs,
    @SerialName("discard_above") val discardAbove: Int,
    @SerialName("longest_route_min") val longestRouteMin: Int,
    @SerialName("largest_army_min") val largestArmyMin: Int,
    @SerialName("award_vp") val awardVp: Int,
    @SerialName("proposals_per_turn") val proposalsPerTurn: Int,
    @SerialName("responses_per_offer") val responsesPerOffer: Int,
)

/** `{min, max}`. */
@Serializable
data class IntRange2(val min: Int, val max: Int)

/** `IslandRules.max_rounds`. */
@Serializable
data class RoundsRule(val min: Int, val max: Int, val default: Int)

/** `IslandRules.terrains[]`; [resource] is absent for the desert. */
@Serializable
data class TerrainCount(val terrain: Terrain, val resource: Resource? = null, val count: Int)

/** `IslandRules.ports[]`. */
@Serializable
data class PortRule(val type: PortType, val rate: Int, val count: Int)

/** `IslandRules.pieces` and `PlayerView.pieces_left`. */
@Serializable
data class Pieces(val roads: Int, val settlements: Int, val cities: Int)

/** `IslandRules.development_deck[]`. */
@Serializable
data class DevCardCount(val card: DevCard, val count: Int)

/** `IslandRules.costs`. */
@Serializable
data class Costs(
    val road: ResourceCounts,
    val settlement: ResourceCounts,
    val city: ResourceCounts,
    @SerialName("development_card") val developmentCard: ResourceCounts,
)

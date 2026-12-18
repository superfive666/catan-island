package io.github.superfive666.catanisland.data.net

import io.github.superfive666.catanisland.domain.ProfileInput
import io.github.superfive666.catanisland.domain.RoomInput
import kotlinx.serialization.SerializationException
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.decodeFromJsonElement
import kotlinx.serialization.json.jsonPrimitive
import kotlinx.serialization.json.longOrNull

/** JSON codecs shared by REST and WebSocket. */
object Wire {
    /**
     * Server -> client. Unknown fields are ignored (additive contract changes never break an older client), but a
     * nullable field without a default stays required: a view missing `pending_trade` or `timer` is rejected.
     */
    val json: Json = Json { ignoreUnknownKeys = true }

    /**
     * Client -> server. Absent optional fields are omitted, and decoding is strict: every request schema is closed
     * (additionalProperties: false), so a body with an extra field (a seat, dice) is not a valid request.
     */
    val requestJson: Json = Json {
        ignoreUnknownKeys = false
        explicitNulls = false
    }
}

/** A decoded WebSocket envelope `{type, seq, data}`. */
sealed interface WsMessage {
    /** Per-connection sequence number, always >= 1. */
    val seq: Long

    data class Hello(override val seq: Long, val data: WsHello) : WsMessage
    data class RoomState(override val seq: Long, val room: Room) : WsMessage
    data class GameState(override val seq: Long, val state: WsGameState) : WsMessage
    data class RoomClosed(override val seq: Long, val data: WsRoomClosed) : WsMessage

    /** A message type this client does not know; ignored per the contract. */
    data class Unknown(override val seq: Long, val type: String) : WsMessage

    companion object {
        const val TYPE_HELLO = "hello"
        const val TYPE_ROOM_STATE = "room.state"
        const val TYPE_GAME_STATE = "game.state"
        const val TYPE_ROOM_CLOSED = "room.closed"

        /**
         * Parses one text frame. Throws [SerializationException] or [IllegalArgumentException] for a frame that
         * breaks the envelope: missing fields, `seq` < 1, or a known type whose data does not match its schema.
         */
        fun parse(text: String): WsMessage {
            val root = Wire.json.parseToJsonElement(text) as? JsonObject
                ?: throw SerializationException("envelope is not an object")
            val type = root["type"]?.jsonPrimitive?.takeIf { it.isString }?.content
                ?: throw SerializationException("envelope.type missing")
            val seq = root["seq"]?.jsonPrimitive?.longOrNull ?: throw SerializationException("envelope.seq missing")
            require(seq >= 1) { "envelope.seq must be >= 1, got $seq" }
            val data = root["data"] as? JsonObject ?: throw SerializationException("envelope.data missing")
            return when (type) {
                TYPE_HELLO -> Hello(seq, Wire.json.decodeFromJsonElement(data))
                TYPE_ROOM_STATE -> RoomState(seq, Wire.json.decodeFromJsonElement(data))
                TYPE_GAME_STATE -> GameState(seq, Wire.json.decodeFromJsonElement(data))
                TYPE_ROOM_CLOSED -> RoomClosed(seq, Wire.json.decodeFromJsonElement(data))
                else -> Unknown(seq, type)
            }
        }
    }
}

// ---- request validation (mirrors the contract's field rules; the server still checks everything) --------------

/** Seat count bounds (`Room.max_players`). */
const val MIN_PLAYERS = 3
const val MAX_PLAYERS = 4

/** `max_rounds` bounds and the server's default. */
const val MIN_ROUNDS = 20
const val MAX_ROUNDS = 100
const val DEFAULT_ROUNDS = 60

/** Island table sizes (island.json): hex, vertex and edge ids are 0-based indexes into them. */
const val HEX_COUNT = 19
const val VERTEX_COUNT = 54
const val EDGE_COUNT = 72

/** True if every present field is within the contract. */
fun CreateRoomRequest.isValid(): Boolean =
    (password == null || RoomInput.isValidPassword(password) && password.isNotEmpty()) &&
        (maxPlayers == null || maxPlayers in MIN_PLAYERS..MAX_PLAYERS) &&
        (maxRounds == null || maxRounds in MIN_ROUNDS..MAX_ROUNDS)

/** True if the optional turn clock is a positive number of seconds (the server checks its own bounds). */
fun StartGameRequest.isValid(): Boolean = turnSeconds == null || turnSeconds >= 1

/** True if the optional password is 6 ASCII digits. */
fun JoinRoomRequest.isValid(): Boolean =
    password == null || password.isNotEmpty() && RoomInput.isValidPassword(password)

/** True if at least one field is set and each is within the contract. */
fun ProfileUpdate.isValid(): Boolean = (nickname != null || gender != null) &&
    (nickname == null || ProfileInput.isValidNickname(nickname)) &&
    gender != Gender.UNKNOWN

/** True if this request matches its `Action` variant's schema. */
fun ActionRequest.isValid(): Boolean = expectedVersion >= 0 && action.isValid()

/** True if this action matches its variant's schema (ids in range, known resources, counts 1-19). */
fun Action.isValid(): Boolean = when (this) {
    Roll, EndTurn, BuyDevCard, PlayKnight, PlayRoadBuilding, CancelTrade -> true
    is PlaceSettlement -> vertex in 0 until VERTEX_COUNT
    is BuildSettlement -> vertex in 0 until VERTEX_COUNT
    is BuildCity -> vertex in 0 until VERTEX_COUNT
    is PlaceRoad -> edge in 0 until EDGE_COUNT
    is BuildRoad -> edge in 0 until EDGE_COUNT
    is Discard -> cards.isValid()
    is MoveRobber -> hex in 0 until HEX_COUNT && victim in -1 until MAX_PLAYERS
    is PlayMonopoly -> resource.isKnown()
    is PlayInvention -> a.isKnown() && b.isKnown()
    is BankTrade -> give.isKnown() && get.isKnown()
    is ProposeTrade -> give.isValid() && get.isValid()
    is RespondTrade -> when (response) {
        TradeAnswer.ACCEPT, TradeAnswer.REJECT -> give == null && get == null
        TradeAnswer.COUNTER -> give?.isValid() == true && get?.isValid() == true
        TradeAnswer.UNKNOWN -> false
    }
    is ConfirmTrade -> seat in 0 until MAX_PLAYERS
}

private fun Resource.isKnown(): Boolean = this != Resource.UNKNOWN

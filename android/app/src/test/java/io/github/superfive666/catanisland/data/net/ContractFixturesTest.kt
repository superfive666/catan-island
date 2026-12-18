package io.github.superfive666.catanisland.data.net

import io.github.superfive666.catanisland.testing.Fixtures
import java.io.File
import kotlinx.serialization.KSerializer
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/**
 * contracts/examples as fixtures, read straight from the repository so model drift fails the Android build.
 *
 * Valid examples decode with a **strict** codec (unknown keys rejected): a field the contract sends but the model
 * lacks fails here instead of being silently ignored in production. Request examples also re-encode to the same JSON.
 * Every invalid example has an explicit expectation: the client either rejects it, or tolerates it because the
 * contract tells clients to (unknown fields, enum values and event types).
 */
class ContractFixturesTest {
    private val strict = Json { ignoreUnknownKeys = false }

    // ---- valid ----

    @Test
    fun everyValidExample_decodesStrictly() {
        val files = Fixtures.valid()
        assertTrue("no fixtures found in ${Fixtures.dir}", files.size > 40)
        for (file in files) {
            val schema = file.name.substringBefore('.')
            val verify =
                validChecks[schema] ?: throw AssertionError("no client check for schema $schema (${file.name})")
            try {
                verify(file.readText())
            } catch (e: Throwable) {
                throw AssertionError("${file.name}: ${e.message}", e)
            }
        }
    }

    private val validChecks: Map<String, (String) -> Unit> = mapOf(
        "ActionRequest" to { text -> roundTrip(text, ActionRequest.serializer()) { assertTrue(it.isValid()) } },
        "CreateRoomRequest" to { text -> roundTrip(text, CreateRoomRequest.serializer()) { assertTrue(it.isValid()) } },
        "StartGameRequest" to { text -> roundTrip(text, StartGameRequest.serializer()) { assertTrue(it.isValid()) } },
        "AppRelease" to { text -> strict.decodeFromString(AppRelease.serializer(), text) },
        "AuthConfig" to { text -> strict.decodeFromString(AuthConfig.serializer(), text) },
        "Session" to { text -> strict.decodeFromString(Session.serializer(), text) },
        "User" to { text -> strict.decodeFromString(User.serializer(), text) },
        "Room" to { text -> strict.decodeFromString(Room.serializer(), text) },
        "Error" to { text ->
            assertNotEquals(ErrorCode.UNKNOWN, strict.decodeFromString(ErrorBody.serializer(), text).error.code)
        },
        "GameEvent" to { text ->
            assertNotEquals(EventType.UNKNOWN, strict.decodeFromString(GameEvent.serializer(), text).type)
        },
        "GameView" to { text -> checkView(strict.decodeFromString(GameView.serializer(), text)) },
        "WsMessage" to { text -> checkMessage(text) },
    )

    private fun <T> roundTrip(text: String, serializer: KSerializer<T>, check: (T) -> Unit) {
        val value = Wire.requestJson.decodeFromString(serializer, text)
        check(value)
        val original = Json.parseToJsonElement(text)
        assertEquals(original, Json.parseToJsonElement(Wire.requestJson.encodeToString(serializer, value)))
    }

    private fun checkMessage(text: String) {
        val message = WsMessage.parse(text)
        assertFalse("known type decoded as unknown", message is WsMessage.Unknown)
        val data = Json.parseToJsonElement(text).jsonObject.getValue("data")
        when (message) {
            is WsMessage.Hello -> strict.decodeFromJsonElement(WsHello.serializer(), data)
            is WsMessage.RoomState -> strict.decodeFromJsonElement(Room.serializer(), data)
            is WsMessage.GameState -> {
                val state = strict.decodeFromJsonElement(WsGameState.serializer(), data)
                assertEquals(state.version, state.view.version)
                checkView(state.view)
            }
            is WsMessage.RoomClosed -> strict.decodeFromJsonElement(WsRoomClosed.serializer(), data)
            is WsMessage.Unknown -> Unit
        }
    }

    /** Shape rules every view meets: one player per seat, only `you` (or everyone at game over) sees hands. */
    private fun checkView(view: GameView) {
        assertEquals(view.turnOrder.size, view.players.size)
        assertEquals(HEX_COUNT, view.board.terrain.size)
        assertEquals(HEX_COUNT, view.board.tokens.size)
        view.players.forEachIndexed { i, p -> assertEquals(i, p.seat) }
        val over = view.phase == Phase.GAME_OVER
        for (p in view.players) {
            assertEquals("seat ${p.seat} hand visibility", over || p.seat == view.you, p.resources != null)
            assertEquals("seat ${p.seat} vp visibility", over || p.seat == view.you, p.vp != null)
        }
        assertFalse(view.phase == Phase.UNKNOWN)
        view.legalActions.forEach { assertNotEquals(ActionType.UNKNOWN, it.type) }
    }

    // ---- invalid ----

    @Test
    fun everyInvalidExample_hasItsExpectedClientBehaviour() {
        val files = Fixtures.invalid()
        assertTrue(files.isNotEmpty())
        for (file in files) {
            val expectation = invalidExpectations[file.name]
                ?: throw AssertionError(
                    "no client expectation for ${file.name}: decide if the client rejects or tolerates it",
                )
            try {
                expectation(file.readText())
            } catch (e: Throwable) {
                throw AssertionError("${file.name}: ${e.message}", e)
            }
        }
    }

    private val invalidExpectations: Map<String, (String) -> Unit> = buildMap {
        // Requests the client could build: every one is refused before sending (strict decode or validation).
        for (name in listOf(
            "accept-with-terms", "bank-trade-counts", "client-dice", "client-seat", "client-steal-index",
            "confirm-without-seat", "counter-without-terms", "missing-version", "trade-count-too-large",
            "trade-zero-count", "unknown-resource", "unknown-type", "vertex-out-of-range", "victim-below-minus-one",
        )) {
            put("ActionRequest.$name.json") { text ->
                assertRequestRejected(text, ActionRequest.serializer()) { it.isValid() }
            }
        }
        for (name in listOf("fullwidth-digits", "rounds-too-many", "two-players")) {
            put("CreateRoomRequest.$name.json") { text ->
                assertRequestRejected(text, CreateRoomRequest.serializer()) { it.isValid() }
            }
        }
        for (name in listOf("fractional", "unknown-field", "zero")) {
            put("StartGameRequest.$name.json") { text ->
                assertRequestRejected(text, StartGameRequest.serializer()) { it.isValid() }
            }
        }
        // kotlinx reads a quoted number leniently, but the model's Int can only ever be sent as a JSON number.
        put("StartGameRequest.string.json") { text ->
            val request = Wire.requestJson.decodeFromString(StartGameRequest.serializer(), text)
            assertEquals(
                """{"turn_seconds":60}""",
                Wire.requestJson.encodeToString(StartGameRequest.serializer(), request),
            )
        }
        // A view without the reconnect fields (ARCHITECTURE §6.3) or events: not a complete snapshot, rejected.
        for (name in listOf("missing-legal-actions", "missing-pending-trade", "missing-timer")) {
            put("GameView.$name.json") { text ->
                assertRejected { Wire.json.decodeFromString(GameView.serializer(), text) }
            }
        }
        put("WsGameState.null-events.json") { text ->
            assertRejected { Wire.json.decodeFromString(WsGameState.serializer(), text) }
        }
        put("WsMessage.bad-seq.json") { text -> assertRejected { WsMessage.parse(text) } }

        // Tolerated by contract: clients ignore unknown fields, unknown enum values and unknown event types.
        put("Error.engine-only-code.json") { text ->
            assertEquals(ErrorCode.UNKNOWN, Wire.json.decodeFromString(ErrorBody.serializer(), text).error.code)
        }
        put("GameEvent.unknown-type.json") { text ->
            assertEquals(EventType.UNKNOWN, Wire.json.decodeFromString(GameEvent.serializer(), text).type)
        }
        put("WsRoomClosed.result-bad-reason.json") { text ->
            assertEquals(
                GameEndReason.UNKNOWN,
                Wire.json.decodeFromString(WsRoomClosed.serializer(), text).result?.reason,
            )
        }
        put("LegalAction.unknown-target.json") { text ->
            assertEquals(listOf(7), Wire.json.decodeFromString(LegalAction.serializer(), text).edges)
        }
        // Undeclared secrets (deck order, an extra player field) have nowhere to land in the model: dropped.
        put("GameEvent.dev-card-bought-deck-order.json") { text ->
            assertEquals(DevCard.KNIGHT, Wire.json.decodeFromString(GameEvent.serializer(), text).card)
        }
        put("GameView.deck-order.json") { text -> Wire.json.decodeFromString(GameView.serializer(), text) }
        put("GameView.undeclared-player-field.json") { text -> Wire.json.decodeFromString(GameView.serializer(), text) }
        // Events are animation hooks: the client renders from the view and never checks event invariants.
        for (name in listOf("produced-seat-and-shortage", "stolen-two-cards", "trade-confirmed-no-to-seat")) {
            put("GameEvent.$name.json") { text -> Wire.json.decodeFromString(GameEvent.serializer(), text) }
        }
    }

    private fun <T> assertRequestRejected(text: String, serializer: KSerializer<T>, valid: (T) -> Boolean) {
        val decoded = runCatching { Wire.requestJson.decodeFromString(serializer, text) }.getOrNull() ?: return
        assertFalse("accepted: $decoded", valid(decoded))
    }

    private fun assertRejected(block: () -> Any) {
        val result = runCatching(block)
        assertTrue("accepted: ${result.getOrNull()}", result.isFailure)
    }

    // ---- specific wire forms ----

    @Test
    fun authConfig() {
        val config = Wire.json.decodeFromString(AuthConfig.serializer(), Fixtures.read("AuthConfig.json"))
        assertTrue(config.googleClientId.isNotEmpty())
        assertEquals(false, config.devLoginEnabled)
    }

    @Test
    fun appRelease() {
        val release = Wire.json.decodeFromString(AppRelease.serializer(), Fixtures.read("AppRelease.json"))
        assertEquals("/download/catan-island.apk", release.url)
        assertEquals(64, release.sha256.length)
    }

    @Test
    fun island_matchesTheTopologyTables() {
        val island = strict.decodeFromString(Island.serializer(), File(Fixtures.dir, "island.json").readText())
        assertEquals(HEX_COUNT, island.hexes.size)
        assertEquals(VERTEX_COUNT, island.vertices.size)
        assertEquals(EDGE_COUNT, island.edges.size)
        assertEquals(9, island.portSlots.size)
        assertEquals(MIN_PLAYERS, island.rules.players.min)
        assertEquals(MAX_PLAYERS, island.rules.players.max)
        assertEquals(
            RoundsRuleBounds,
            Triple(island.rules.maxRounds.min, island.rules.maxRounds.max, island.rules.maxRounds.default),
        )
        assertEquals(
            listOf(Resource.BRICK, Resource.LUMBER, Resource.WOOL, Resource.GRAIN, Resource.ORE),
            island.rules.resources,
        )
        assertNull(island.rules.terrains.single { it.terrain == Terrain.DESERT }.resource)
    }

    @Test
    fun room_seatsCarryKindNicknameAndOwner() {
        val room = Wire.json.decodeFromString(Room.serializer(), Fixtures.read("Room.open.json"))
        assertEquals(listOf(SeatKind.HUMAN, SeatKind.BOT, SeatKind.EMPTY, SeatKind.EMPTY), room.seats.map { it.kind })
        assertEquals(room.ownerId, room.seats[0].userId)
        assertNull(room.seats[1].userId)
        assertEquals(true, room.seats[0].connected)
        assertNull(room.seats[1].connected)
    }

    @Test
    fun pendingTrade_counterTermsAreOnTheResponse() {
        val message = WsMessage.parse(Fixtures.read("WsMessage.game-state-trade.json")) as WsMessage.GameState
        val trade = requireNotNull(message.state.view.pendingTrade)
        assertEquals(1, trade.fromSeat)
        assertEquals(ResourceCounts(wool = 2), trade.give)
        val counter = trade.responses.single { it.response == ReplyState.COUNTER }
        assertEquals(ResourceCounts(wool = 3), counter.give)
        assertEquals(ResourceCounts(ore = 1), counter.get)
        assertEquals(TimerKind.TRADE_RESPONSE, message.state.view.timer?.kind)
    }

    @Test
    fun actions_encodeToTheContractWireForms() {
        fun encoded(action: Action, version: Int) = Json.parseToJsonElement(
            Wire.requestJson.encodeToString(ActionRequest.serializer(), ActionRequest(version, action)),
        )
        fun fixture(name: String) = Json.parseToJsonElement(Fixtures.read("ActionRequest.$name.json"))
        fun version(name: String) = (fixture(name) as JsonObject).getValue("expected_version").toString().toInt()
        val counter = RespondTrade.counter(ResourceCounts(wool = 3), ResourceCounts(ore = 1))
        assertEquals(fixture("respond-counter"), encoded(counter, version("respond-counter")))
        assertEquals(fixture("confirm-trade"), encoded(ConfirmTrade(seat = 1), version("confirm-trade")))
        assertEquals(fixture("roll"), encoded(Roll, version("roll")))
    }

    @Test
    fun redactedEvents_omitWhatTheRecipientMayNotSee() {
        val bystander = Wire.json.decodeFromString(
            GameEvent.serializer(),
            Fixtures.read("GameEvent.stolen-bystander.json"),
        )
        assertNull(bystander.resource)
        val thief = Wire.json.decodeFromString(GameEvent.serializer(), Fixtures.read("GameEvent.stolen-thief.json"))
        assertNotNull(thief.resource)
        val others = Wire.json.decodeFromString(
            GameEvent.serializer(),
            Fixtures.read("GameEvent.dev-card-bought-others.json"),
        )
        assertNull(others.card)
    }

    private companion object {
        val RoundsRuleBounds = Triple(MIN_ROUNDS, MAX_ROUNDS, DEFAULT_ROUNDS)
    }
}

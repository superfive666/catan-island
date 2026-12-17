package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.net.EventType
import io.github.superfive666.catanisland.data.net.GameEvent
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.ResourceCounts
import io.github.superfive666.catanisland.data.net.Wire
import io.github.superfive666.catanisland.data.net.WsGameState
import io.github.superfive666.catanisland.testing.Fixtures
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The pure table derivation, flash notices and countdown over the contract fixtures. */
class TableTest {
    private fun view(name: String): GameView = Wire.json.decodeFromString(GameView.serializer(), Fixtures.read(name))

    private fun state(name: String): WsGameState = Wire.json.decodeFromJsonElement(
        WsGameState.serializer(),
        Wire.json.parseToJsonElement(Fixtures.read(name)).jsonObject.getValue("data"),
    )

    @Test
    fun setup_picksFromTheLegalCorners_andDropsAnIllegalSelection() {
        val v = view("GameView.setup.json")
        val t = table(v, Target.Vertex(0))
        assertEquals(Mode.SETUP_SETTLEMENT, t.mode)
        assertEquals(v.legalActions.single().vertices!!.toSet(), (t.pick as Pick.Vertices).ids)
        assertEquals(Target.Vertex(0), t.selected)
        assertEquals(1, t.setupRound) // 3 settlements placed of 4 seats: still the first pass
        assertEquals(listOf(2), t.waitingOn)
        // Corner 7 is not listed (distance rule), and an edge is the wrong kind of target.
        assertNull(table(v, Target.Vertex(7)).selected)
        assertNull(table(v, Target.Edge(0)).selected)
    }

    @Test
    fun setupRound_isTheSecondPassOnceEverySeatPlacedOnce() {
        val v = view("GameView.setup.json")
        val more = v.board.buildings + v.board.buildings.first().copy(vertex = 40, seat = 2)
        assertEquals(2, table(v.copy(board = v.board.copy(buildings = more)), null).setupRound)
        assertNull(table(view("GameView.move-robber.json"), null).setupRound)
    }

    @Test
    fun discard_isMine_whileOthersMayStillBeDiscarding() {
        val v = state("WsMessage.game-state-discard.json").view
        val t = table(v, null)
        assertEquals(Mode.DISCARD, t.mode)
        assertEquals(4, t.discardCount)
        assertEquals(listOf(1, 3), t.waitingOn)
        assertEquals(Pick.None, t.pick)
        // Once mine is in, the same phase is just waiting on seat 1.
        val after = v.copy(
            legalActions = emptyList(),
            discardPending = listOf(1),
            timer = v.timer!!.copy(seats = listOf(1)),
        )
        assertEquals(Mode.WAITING, table(after, null).mode)
        assertEquals(listOf(1), table(after, null).waitingOn)
    }

    @Test
    fun robber_offersEveryLegalTile_andTheSelectedTilesVictims() {
        val v = view("GameView.move-robber.json")
        val t = table(v, Target.Hex(4))
        assertEquals(Mode.ROBBER, t.mode)
        assertEquals(18, (t.pick as Pick.RobberHexes).victims.size)
        assertEquals(listOf(1, 2), t.victims)
        assertEquals(emptyList<Int>(), table(v, Target.Hex(2)).victims)
        // The robber's own tile is not a target.
        assertNull(table(v, Target.Hex(v.board.robberHex)).selected)
    }

    @Test
    fun main_endsTheTurn_gameOver_andWatching() {
        val main = table(state("WsMessage.game-state-main.json").view, null)
        assertEquals(Mode.MAIN, main.mode)
        assertTrue(main.canEndTurn)
        assertFalse(main.canRoll)
        assertEquals(Pick.None, main.pick) // building is the next task: no board pick in main yet

        assertEquals(Mode.GAME_OVER, table(view("GameView.game-over.json"), null).mode)
        val roll = state("WsMessage.game-state-main.json").view.let {
            it.copy(legalActions = emptyList(), currentSeat = 2)
        }
        assertEquals(Mode.WAITING, table(roll, null).mode)
        assertEquals(listOf(1), table(roll, null).waitingOn) // the timer's seats win over the current seat
    }

    @Test
    fun discardDraft_staysWithinTheHandAndTheRequiredCount() {
        val hand = Hand(brick = 0, lumber = 1, wool = 2, grain = 6, ore = 0)
        var draft = emptyMap<Resource, Int>()
        repeat(9) { draft = adjustedDiscard(draft, Resource.WOOL, 1, hand, 4) }
        assertEquals(mapOf(Resource.WOOL to 2), draft) // only 2 wool held
        repeat(9) { draft = adjustedDiscard(draft, Resource.GRAIN, 1, hand, 4) }
        assertEquals(mapOf(Resource.WOOL to 2, Resource.GRAIN to 2), draft) // 4 in total
        draft = adjustedDiscard(draft, Resource.BRICK, 1, hand, 4)
        assertEquals(4, draft.values.sum())
        draft = adjustedDiscard(draft, Resource.WOOL, -5, hand, 4)
        assertEquals(mapOf(Resource.GRAIN to 2), draft)
    }

    @Test
    fun flash_showsTheRollAndWhoCollected() {
        val flash = flashOf(state("WsMessage.game-state-main.json"))!!
        assertEquals(listOf(6, 3), flash.dice)
        assertEquals(
            FlashLine.Produced(1, listOf(Resource.WOOL to 1, Resource.GRAIN to 1)),
            flash.lines.first(),
        )
        assertEquals(3, flash.lines.size)
    }

    @Test
    fun flash_nothingProduced_stolen_andNoFlashForQuietPushes() {
        val base = state("WsMessage.game-state-main.json")
        val dry = base.copy(events = listOf(GameEvent(EventType.DICE_ROLLED, seat = 1, dice = listOf(1, 1))))
        assertEquals(listOf(FlashLine.NothingProduced), flashOf(dry)!!.lines)
        val seven = base.copy(events = listOf(GameEvent(EventType.DICE_ROLLED, seat = 1, dice = listOf(3, 4))))
        assertEquals(emptyList<FlashLine>(), flashOf(seven)!!.lines)
        val stolen = base.copy(
            events = listOf(
                GameEvent(EventType.ROBBER_MOVED, seat = 1, hex = 4),
                GameEvent(EventType.STOLEN, seat = 2, toSeat = 1, resource = Resource.ORE, count = 1),
                GameEvent(EventType.DISCARDED, seat = 3, cards = ResourceCounts(grain = 3, ore = 1)),
            ),
        )
        assertEquals(
            listOf(FlashLine.Stolen(1, 2, Resource.ORE), FlashLine.Discarded(3, 4)),
            flashOf(stolen)!!.lines,
        )
        assertNull(flashOf(base.copy(events = listOf(GameEvent(EventType.TURN_STARTED, seat = 2)))))
    }

    @Test
    fun countdown_correctsForClockSkew() {
        val serverNow = parseInstantMs("2026-12-17T08:00:00Z")!!
        val clock = ServerClock(serverNow, receivedAtMs = 1_000)
        val deadline = parseInstantMs("2026-12-17T08:00:31.5Z")!!
        assertEquals(31_500, clock.remainingMs(deadline, nowMs = 1_000))
        assertEquals(21_500, clock.remainingMs(deadline, nowMs = 11_000))
        assertEquals(0, clock.remainingMs(deadline, nowMs = 99_000))
        assertEquals(32, countdownSeconds(31_500))
        assertEquals(0, countdownSeconds(0))
        assertEquals(parseInstantMs("2026-12-17T08:00:00Z"), parseInstantMs("2026-12-17T16:00:00+08:00"))
        assertNull(parseInstantMs("soon"))
        assertNull(ServerClock.of("soon", 0))
    }
}

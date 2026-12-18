package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.audio.Sound
import io.github.superfive666.catanisland.data.net.EventType
import io.github.superfive666.catanisland.data.net.GameEvent
import io.github.superfive666.catanisland.data.net.Wire
import io.github.superfive666.catanisland.data.net.WsGameState
import io.github.superfive666.catanisland.testing.Fixtures
import io.github.superfive666.catanisland.testing.Samples
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** Which sounds one push makes, and when, over the contract fixtures. */
class CueTest {
    private val main: WsGameState = Wire.json.decodeFromJsonElement(
        WsGameState.serializer(),
        Wire.json.parseToJsonElement(Fixtures.read("WsMessage.game-state-main.json")).jsonObject.getValue("data"),
    )

    private fun with(vararg types: EventType) = main.copy(events = types.map { GameEvent(it, seat = 1) })

    @Test
    fun roll_diceAtOnce_thenOneRisingNotePerEarningSeatAsTheTallyDeals() {
        // The fixture: a bot rolls 9 and three seats collect.
        val cues = cuesOf(main, harvestOf(main, receivedAtMs = 0))
        assertEquals(Cue(Sound.DICE, 0), cues.first())
        val notes = cues.filter { it.sound == Sound.HARVEST }
        val dealt = (0..2).map { HARVEST_DEAL_MS + it * HARVEST_STAGGER_MS }
        assertEquals(dealt, notes.map { it.atMs })
        assertEquals(listOf(1f, 9f / 8f, 5f / 4f), notes.map { it.rate })
        assertTrue(notes.all { it.atMs < 1_500 }) // inside the animation grace, like the deal itself
    }

    @Test
    fun noShow_noNotes_butTheDiceStillSound() {
        // A seven, a dry roll, or a show that already ran out: the push still rolled.
        assertEquals(listOf(Cue(Sound.DICE, 0)), cuesOf(main, harvest = null))
    }

    @Test
    fun eachKindSoundsOncePerPush() {
        val built = with(EventType.ROAD_BUILT, EventType.ROAD_BUILT, EventType.SETTLEMENT_BUILT)
        assertEquals(listOf(Cue(Sound.BUILD, 0)), cuesOf(built, null))
        assertEquals(listOf(Sound.BUILD), cuesOf(with(EventType.SETTLEMENT_PLACED), null).map { it.sound })
        assertEquals(listOf(Sound.BUILD), cuesOf(with(EventType.CITY_BUILT), null).map { it.sound })
        val traded = with(EventType.TRADE_CONFIRMED, EventType.TRADE_CONFIRMED)
        assertEquals(listOf(Sound.TRADE), cuesOf(traded, null).map { it.sound })
        assertEquals(listOf(Sound.TRADE), cuesOf(with(EventType.BANK_TRADED), null).map { it.sound })
    }

    @Test
    fun knight_hasItsCall_andTheRobberSoundsOnItsOwnMove() {
        assertEquals(listOf(Sound.KNIGHT), cuesOf(with(EventType.KNIGHT_PLAYED), null).map { it.sound })
        val both = with(EventType.KNIGHT_PLAYED, EventType.ROBBER_MOVED, EventType.STOLEN)
        assertEquals(listOf(Sound.KNIGHT), cuesOf(both, null).map { it.sound })
        val robbed = with(EventType.ROBBER_MOVED, EventType.STOLEN)
        assertEquals(listOf(Sound.ROBBER), cuesOf(robbed, null).map { it.sound })
    }

    @Test
    fun gameOver_victoryForTheWinner_defeatForEveryoneElse() {
        val over = Samples.gameOver(90).let { it.copy(events = listOf(GameEvent(EventType.GAME_OVER, seat = 0))) }
        val winner = over.view.winnerSeat!!
        val won = over.copy(view = over.view.copy(you = winner))
        val lost = over.copy(view = over.view.copy(you = (winner + 1) % over.view.players.size))
        assertEquals(listOf(Sound.VICTORY), cuesOf(won, null).map { it.sound })
        assertEquals(listOf(Sound.DEFEAT), cuesOf(lost, null).map { it.sound })
    }

    @Test
    fun quietEvents_makeNoSound() {
        val quiet = with(EventType.TURN_STARTED, EventType.DISCARDED, EventType.DEV_CARD_BOUGHT, EventType.UNKNOWN)
        assertTrue(cuesOf(quiet, null).isEmpty())
    }
}

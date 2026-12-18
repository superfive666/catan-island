package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.GameFeed
import io.github.superfive666.catanisland.data.net.EventType
import io.github.superfive666.catanisland.data.net.GameEvent
import io.github.superfive666.catanisland.data.net.Resource
import io.github.superfive666.catanisland.data.net.ResourceCounts
import io.github.superfive666.catanisland.data.net.Wire
import io.github.superfive666.catanisland.data.net.WsGameState
import io.github.superfive666.catanisland.testing.Fixtures
import kotlinx.serialization.json.jsonObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

/** The production show's pure model: what a push's events stage, and which pushes stage nothing. */
class HarvestTest {
    private val main: WsGameState = Wire.json.decodeFromJsonElement(
        WsGameState.serializer(),
        Wire.json.parseToJsonElement(Fixtures.read("WsMessage.game-state-main.json")).jsonObject.getValue("data"),
    )

    private fun rolled(seat: Int, vararg dice: Int, more: List<GameEvent> = emptyList()) = main.copy(
        events = listOf(GameEvent(EventType.DICE_ROLLED, seat = seat, dice = dice.toList())) + more,
    )

    private fun produced(seat: Int, cards: ResourceCounts) = GameEvent(EventType.PRODUCED, seat = seat, cards = cards)

    private fun short(r: Resource) = GameEvent(EventType.PRODUCED, resource = r, reason = "shortage")

    @Test
    fun manySeats_inTurnOrder_withEachSeatsCards() {
        // The fixture: a bot (seat 1) rolls 9; seats 1, 2 and 3 collect; the turn order is 3, 2, 1, 0.
        val h = harvestOf(main, receivedAtMs = 100)!!
        assertEquals(main.version, h.version)
        assertEquals(1, h.roller)
        assertEquals(listOf(6, 3), h.dice)
        assertEquals(listOf(3, 2, 1), h.grants.map { it.seat })
        assertEquals(listOf(Resource.WOOL to 1, Resource.GRAIN to 1), h.grantOf(1)!!.cards)
        assertEquals(1, h.grantOf(2)!!.total)
        assertNull(h.grantOf(0))
        assertEquals(emptyList<Resource>(), h.shortages)
        assertFalse(h.seven)
    }

    @Test
    fun oneSeat_collectsAlone() {
        val h = harvestOf(rolled(0, 2, 2, more = listOf(produced(0, ResourceCounts(ore = 2)))), 0)!!
        assertEquals(listOf(Grant(0, listOf(Resource.ORE to 2))), h.grants)
        assertEquals(0, h.roller)
    }

    @Test
    fun seven_producesNothing() {
        val h = harvestOf(rolled(2, 3, 4), 0)!!
        assertTrue(h.seven)
        assertTrue(h.grants.isEmpty())
        assertTrue(h.shortages.isEmpty())
    }

    @Test
    fun shortage_namesTheWithheldResource_besideTheOthersGrants() {
        val events = listOf(short(Resource.ORE), produced(3, ResourceCounts(brick = 1)), short(Resource.ORE))
        val h = harvestOf(rolled(3, 5, 5, more = events), 0)!!
        assertEquals(listOf(Resource.ORE), h.shortages)
        assertEquals(listOf(Grant(3, listOf(Resource.BRICK to 1))), h.grants)
    }

    @Test
    fun noDice_noShow_andEmptyGrantsAreDropped() {
        assertNull(harvestOf(main.copy(events = listOf(GameEvent(EventType.TURN_STARTED, seat = 2))), 0))
        val dry = harvestOf(rolled(1, 1, 2, more = listOf(produced(2, ResourceCounts()))), 0)!!
        assertTrue(dry.grants.isEmpty())
    }

    @Test
    fun remaining_runsFromTheArrival() {
        val h = harvestOf(main, receivedAtMs = 1_000)!!
        assertEquals(HARVEST_MS, h.remainingMs(1_000))
        assertEquals(HARVEST_MS - 400, h.remainingMs(1_400))
        assertEquals(0L, h.remainingMs(1_000 + HARVEST_MS + 1))
    }

    @Test
    fun staged_onlyForANewerLivePush_stillInTime() {
        val before = GameFeed("1", main.copy(version = main.version - 1, events = emptyList()), 0, live = true)
        val roll = GameFeed("1", main, receivedAtMs = 500, live = true)
        assertNotNull(stagedHarvest(before, roll, nowMs = 600))
        // A connect snapshot or REST re-read (catch-up) never replays what was missed.
        assertNull(stagedHarvest(before, roll.copy(live = false), nowMs = 600))
        // The first snapshot a screen sees is a catch-up too.
        assertNull(stagedHarvest(null, roll, nowMs = 600))
        // Not newer (a duplicate) or too old to start: nothing.
        assertNull(stagedHarvest(roll, roll, nowMs = 600))
        assertNull(stagedHarvest(before, roll, nowMs = 500 + HARVEST_MS))
    }
}

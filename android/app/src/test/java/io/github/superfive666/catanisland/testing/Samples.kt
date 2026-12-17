package io.github.superfive666.catanisland.testing

import io.github.superfive666.catanisland.data.net.Room
import io.github.superfive666.catanisland.data.net.RoomStatus
import io.github.superfive666.catanisland.data.net.Wire
import io.github.superfive666.catanisland.data.net.WsGameState

/** Small builders over the contract fixtures. */
object Samples {
    /** `Room.open.json` with [number] and [status]. */
    fun room(number: String = "482913", status: RoomStatus = RoomStatus.OPEN): Room = Wire.json.decodeFromString(
        Room.serializer(),
        Fixtures.read("Room.open.json"),
    ).copy(number = number, status = status)

    /** The fixture game state at [version]. */
    fun game(version: Int): WsGameState = FakeServer.gameState().let {
        it.copy(version = version, view = it.view.copy(version = version))
    }
}

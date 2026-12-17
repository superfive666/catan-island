package io.github.superfive666.catanisland.ui.lobby

import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.RoomGame
import io.github.superfive666.catanisland.data.net.CreateRoomRequest
import io.github.superfive666.catanisland.data.net.RoomStatus
import io.github.superfive666.catanisland.data.net.SeatKind
import io.github.superfive666.catanisland.testing.await
import io.github.superfive666.catanisland.ui.ViewModelTestBase
import io.github.superfive666.catanisland.ui.common.UiText
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class LobbyViewModelTest : ViewModelTestBase() {
    @Test
    fun owner_addsAndRemovesBots_thenStarts() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        c.repo.createRoom(CreateRoomRequest(maxPlayers = 3))
        val vm = LobbyViewModel(c.repo)
        vm.addBot()
        vm.command.settled()
        assertEquals(SeatKind.BOT, c.repo.roomGame.value.room!!.seats[1].kind)
        vm.removeBot(1)
        vm.command.settled()
        assertEquals(SeatKind.EMPTY, c.repo.roomGame.value.room!!.seats[1].kind)
        vm.start()
        assertNull(vm.command.settled().error)
        assertEquals(RoomStatus.PLAYING, c.repo.roomGame.value.room!!.status)
        await(c.repo.roomGame) { it.game != null }
    }

    @Test
    fun guest_getsForbiddenForOwnerControls_andCanLeave() = runBlocking<Unit> {
        val owner = client()
        owner.signIn("ada")
        val number = owner.repo.createRoom(CreateRoomRequest()).number
        val guest = client()
        guest.signIn("bob")
        guest.repo.joinRoom(number, null)
        val vm = LobbyViewModel(guest.repo)
        vm.addBot()
        assertEquals(UiText(R.string.err_forbidden), vm.command.settled().error)
        vm.clearError()
        vm.leave()
        assertNull(vm.command.settled().error)
        assertEquals(RoomGame(), guest.repo.roomGame.value)
    }
}

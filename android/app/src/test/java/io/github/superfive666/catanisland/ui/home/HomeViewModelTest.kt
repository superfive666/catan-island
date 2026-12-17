package io.github.superfive666.catanisland.ui.home

import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.net.SeatKind
import io.github.superfive666.catanisland.testing.await
import io.github.superfive666.catanisland.ui.ViewModelTestBase
import io.github.superfive666.catanisland.ui.common.UiText
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class HomeViewModelTest : ViewModelTestBase() {
    @Test
    fun createRoom_sendsTheFormAndClosesTheDialog() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        val vm = HomeViewModel(c.repo)
        vm.open(HomePanel.CREATE)
        vm.onMaxPlayers(3)
        vm.onMaxRounds(40)
        vm.onCreatePassword("04x29１17") // only ASCII digits survive
        assertEquals("042917", vm.create.value.password)
        vm.submitCreate()
        assertNull(vm.command.settled().error)
        assertNull(vm.panel.value)
        val room = c.repo.roomGame.value.room!!
        assertEquals(3, room.maxPlayers)
        assertEquals(40, room.maxRounds)
        assertTrue(room.hasPassword)
    }

    @Test
    fun joinRoom_byNumberAndPassword() = runBlocking<Unit> {
        val owner = client()
        owner.signIn("ada")
        val vm0 = HomeViewModel(owner.repo)
        vm0.open(HomePanel.CREATE)
        vm0.onCreatePassword("042917")
        vm0.submitCreate()
        vm0.command.settled()
        val number = owner.repo.roomGame.value.room!!.number

        val guest = client()
        guest.signIn("bob")
        val vm = HomeViewModel(guest.repo)
        vm.open(HomePanel.JOIN)
        vm.onJoinNumber(number)
        vm.onJoinPassword("111111")
        vm.submitJoin()
        assertEquals(UiText(R.string.err_wrong_password), vm.command.settled().error)
        assertEquals(HomePanel.JOIN, vm.panel.value)

        vm.onJoinPassword("042917")
        vm.submitJoin()
        assertNull(vm.command.settled().error)
        assertEquals(SeatKind.HUMAN, guest.repo.roomGame.value.room!!.seats[1].kind)
        // The owner's lobby learns about the guest through its room.state push.
        await(owner.repo.roomGame) { rg -> rg.room?.seats?.any { it.nickname == "bob" } == true }
    }

    @Test
    fun incompleteOrMalformedInput_cannotBeSubmitted() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        val vm = HomeViewModel(c.repo)
        vm.open(HomePanel.JOIN)
        vm.onJoinNumber("04829")
        assertTrue(vm.join.value.numberValid) // still typing
        assertFalse(vm.join.value.canSubmit)
        vm.onJoinNumber("048291")
        assertFalse(vm.join.value.numberValid)
        val before = server.web.requestCount
        vm.submitJoin()
        assertEquals(before, server.web.requestCount)
        vm.onJoinNumber("482913")
        vm.onJoinPassword("123")
        assertFalse(vm.join.value.canSubmit)
    }

    @Test
    fun unknownRoom_showsNotFound() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        val vm = HomeViewModel(c.repo)
        vm.open(HomePanel.JOIN)
        vm.onJoinNumber("999999")
        vm.submitJoin()
        assertEquals(UiText(R.string.err_not_found), vm.command.settled().error)
    }
}

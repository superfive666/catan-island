package io.github.superfive666.catanisland.ui.profile

import io.github.superfive666.catanisland.data.AuthState
import io.github.superfive666.catanisland.ui.ViewModelTestBase
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ProfileViewModelTest : ViewModelTestBase() {
    @Test
    fun savesATrimmedNickname() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        val vm = ProfileViewModel(c.repo, "ada")
        vm.onNickname("  Ada L-2  ")
        assertTrue(vm.nicknameValid())
        vm.save()
        assertNull(vm.command.settled().error)
        assertTrue(vm.saved.value)
        assertEquals("Ada L-2", vm.nickname.value)
        assertEquals("Ada L-2", (c.repo.auth.value as AuthState.SignedIn).user.nickname)
    }

    @Test
    fun invalidNickname_isNeverSent() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        val vm = ProfileViewModel(c.repo, "ada")
        vm.command.settled()
        for (bad in listOf("", "   ", "<b>hi</b>", "a".repeat(21))) {
            vm.onNickname(bad)
            assertFalse(bad, vm.nicknameValid())
            vm.save()
        }
        // Background traffic (socket upgrade, room sync) may still run; no profile update may be among it.
        assertFalse(server.calls.contains("PATCH /api/v1/me"))
    }

    @Test
    fun signOut_endsTheSession() = runBlocking<Unit> {
        val c = client()
        c.signIn("ada")
        val vm = ProfileViewModel(c.repo, "ada")
        vm.signOut()
        vm.command.settled()
        assertEquals(AuthState.SignedOut(), c.repo.auth.value)
    }
}

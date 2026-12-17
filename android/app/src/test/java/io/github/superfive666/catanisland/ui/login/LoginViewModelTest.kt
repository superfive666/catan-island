package io.github.superfive666.catanisland.ui.login

import io.github.superfive666.catanisland.R
import io.github.superfive666.catanisland.data.AuthState
import io.github.superfive666.catanisland.testing.await
import io.github.superfive666.catanisland.ui.ViewModelTestBase
import io.github.superfive666.catanisland.ui.common.UiText
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LoginViewModelTest : ViewModelTestBase() {
    @Test
    fun loadsTheServersOptions_andSignsInWithDevLogin() = runBlocking<Unit> {
        val c = client()
        val vm = LoginViewModel(c.repo, c.api)
        val ready = await(vm.options) { it is LoginOptions.Ready } as LoginOptions.Ready
        assertTrue(ready.config.devLoginEnabled)
        assertFalse(ready.google)

        vm.onUsername("Ada Lovelace!")
        assertEquals("adalovelace", vm.username.value)
        vm.loginDev()
        assertEquals(null, vm.command.settled().error)
        assertEquals("adalovelace", (c.repo.auth.value as AuthState.SignedIn).user.nickname)
    }

    @Test
    fun invalidUsername_isRefusedLocally() = runBlocking<Unit> {
        val c = client()
        val vm = LoginViewModel(c.repo, c.api)
        await(vm.options) { it is LoginOptions.Ready }
        val before = server.web.requestCount
        vm.onUsername("ab")
        vm.loginDev()
        assertEquals(UiText(R.string.login_username_rule), vm.command.value.error)
        assertEquals(before, server.web.requestCount)
    }

    @Test
    fun unreachableServer_offersRetry() = runBlocking<Unit> {
        val c = client()
        server.shutdown()
        val vm = LoginViewModel(c.repo, c.api)
        await(vm.options) { it == LoginOptions.Failed }
    }
}

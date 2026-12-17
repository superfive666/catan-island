package io.github.superfive666.catanisland.ui

import io.github.superfive666.catanisland.testing.FakeServer
import io.github.superfive666.catanisland.testing.MainDispatcherRule
import io.github.superfive666.catanisland.testing.TestClient
import io.github.superfive666.catanisland.testing.await
import io.github.superfive666.catanisland.ui.common.CommandState
import kotlinx.coroutines.flow.StateFlow
import org.junit.After
import org.junit.Before
import org.junit.Rule

/** A fake server and the real client stack for ViewModel tests. */
abstract class ViewModelTestBase {
    @get:Rule
    val main = MainDispatcherRule()

    protected val server = FakeServer()
    private val clients = mutableListOf<TestClient>()

    @Before
    fun startServer() = server.start()

    @After
    fun stopServer() {
        clients.forEach { it.close() }
        server.shutdown()
    }

    protected fun client(): TestClient = TestClient(server.url).also { clients += it }

    /** Waits for the command started just before to finish. */
    protected suspend fun StateFlow<CommandState>.settled(): CommandState = await(this) { !it.busy }
}

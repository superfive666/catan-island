package io.github.superfive666.catanisland.ui

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import io.github.superfive666.catanisland.data.CatIslandRepository
import io.github.superfive666.catanisland.data.net.Room
import io.github.superfive666.catanisland.ui.nav.NavState
import io.github.superfive666.catanisland.ui.nav.Navigation
import io.github.superfive666.catanisland.ui.nav.Screen
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch

/** Owns the back stack: follows session and room state through [Navigation] and takes the user's opens and backs. */
class AppViewModel(private val repo: CatIslandRepository) : ViewModel() {
    private val _nav = MutableStateFlow(Navigation.initial)

    /** The back stack. */
    val nav: StateFlow<NavState> = _nav.asStateFlow()

    init {
        viewModelScope.launch {
            var previous: Room? = null
            combine(repo.auth, repo.roomGame) { auth, rg -> Triple(auth, rg.room, rg.finished?.roomNumber) }
                .distinctUntilChanged()
                .collect { (auth, room, finished) ->
                    _nav.update { Navigation.reconcile(it, auth, previous, room, finished) }
                    previous = room
                }
        }
    }

    /** Opens [screen] on top of the current one. */
    fun open(screen: Screen) = _nav.update { Navigation.open(it, screen) }

    /** Pops the top screen. */
    fun back() = _nav.update { Navigation.back(it) }
}

package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.net.ActionType
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Resource

/** A panel opened over the island (the dock keeps the decision's buttons). */
enum class Sheet {
    /** Trade with the supply at my rates. */
    BANK,

    /** Compose an offer to every other seat. */
    OFFER,

    /** Answer the open offer with other terms. */
    COUNTER,

    /** My development cards. */
    CARDS,

    /** Monopoly: pick the resource. */
    MONOPOLY,

    /** Invention: pick two resources. */
    INVENTION,
}

/**
 * What the local player is composing and has not sent: a picked target, a build tool, a discard, an open sheet and
 * its drafts. Everything else on the table comes from the latest view.
 */
data class Composing(
    val selection: Target? = null,
    val tool: BuildTool? = null,
    val discard: Map<Resource, Int> = emptyMap(),
    val sheet: Sheet? = null,
    val trade: TradeDraft = TradeDraft(),
    val bank: BankDraft = BankDraft(),
    val monopoly: Resource? = null,
    val invention: List<Resource> = emptyList(),
)

/** [sheet] while [view] still allows it (an offer that closed closes its counter, a turn that ended its bank). */
fun sheetAllowed(view: GameView, mode: Mode, sheet: Sheet?): Sheet? = sheet?.takeIf {
    when (it) {
        Sheet.BANK -> mode == Mode.MAIN
        Sheet.OFFER -> mode == Mode.MAIN && view.can(ActionType.PROPOSE_TRADE)
        Sheet.COUNTER -> mode == Mode.RESPONDING
        Sheet.CARDS -> mode == Mode.ROLL || mode == Mode.MAIN
        Sheet.MONOPOLY -> view.can(ActionType.PLAY_MONOPOLY)
        Sheet.INVENTION -> view.can(ActionType.PLAY_INVENTION)
    }
}

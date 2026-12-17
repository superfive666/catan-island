package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.data.net.BuildingKind
import io.github.superfive666.catanisland.data.net.DevCard
import io.github.superfive666.catanisland.data.net.GameView
import io.github.superfive666.catanisland.data.net.Hand
import io.github.superfive666.catanisland.data.net.PlayerKind
import io.github.superfive666.catanisland.data.net.PlayerView

/** One seat's line on the results screen, with where its points came from. */
data class Standing(
    val rank: Int,
    val seat: Int,
    val name: String,
    val bot: Boolean,
    val winner: Boolean,
    /** Total VP: the revealed `vp` at game over, else the public VP (hidden cards unknown). */
    val vp: Int,
    val settlements: Int,
    val cities: Int,
    val longestRoute: Boolean,
    val largestArmy: Boolean,
    /** Victory point cards, revealed at game over; null when still hidden. */
    val vpCards: Int?,
    /** The hand, revealed at game over; null when still hidden. */
    val hand: Hand?,
    val knights: Int,
)

/**
 * The final standings of [view]: the winner first, then by VP, ties in turn order (GAME-RULES §10). [winner] is the
 * view's `winner_seat`, or the `room.closed` result's when the final view never arrived. At `game_over` every
 * hand, VP card and total is revealed (GAME-RULES §11); before it only public numbers are known.
 */
fun standings(view: GameView, winner: Int? = view.winnerSeat): List<Standing> {
    val order = view.turnOrder
    val sorted = view.players.sortedWith(
        compareByDescending<PlayerView> { it.seat == winner }
            .thenByDescending { it.vp ?: it.publicVp }
            .thenBy { order.indexOf(it.seat).let { i -> if (i < 0) Int.MAX_VALUE else i } },
    )
    return sorted.mapIndexed { i, p ->
        val buildings = view.board.buildings.filter { it.seat == p.seat }
        Standing(
            rank = i + 1,
            seat = p.seat,
            name = p.name,
            bot = p.kind == PlayerKind.BOT,
            winner = p.seat == winner,
            vp = p.vp ?: p.publicVp,
            settlements = buildings.count { it.kind == BuildingKind.SETTLEMENT },
            cities = buildings.count { it.kind == BuildingKind.CITY },
            longestRoute = view.longestRouteSeat == p.seat,
            largestArmy = view.largestArmySeat == p.seat,
            vpCards = p.devCards?.count { it.card == DevCard.VICTORY_POINT },
            hand = p.resources,
            knights = p.knightsPlayed,
        )
    }
}

package io.github.superfive666.catanisland.testing

import io.github.superfive666.catanisland.data.net.GameView

/**
 * Of the legal road [edges], one that heads for a settlement spot: an edge reaching a free corner (distance rule)
 * first, then one reaching a corner next to a free one, else the lowest id.
 */
fun roadTowardsASpot(view: GameView, edges: Collection<Int>): Int {
    val island = FakeGame.island()
    val occupied = view.board.buildings.map { it.vertex }.toSet()
    fun free(v: Int) = v !in occupied && island.vertices[v].vertices.none { it in occupied }
    fun score(e: Int): Int {
        val ends = island.edges[e].vertices
        return when {
            ends.any(::free) -> 2
            ends.any { v -> island.vertices[v].vertices.any(::free) } -> 1
            else -> 0
        }
    }
    return edges.sorted().maxBy(::score)
}

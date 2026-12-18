package io.github.superfive666.catanisland.ui.game

import io.github.superfive666.catanisland.audio.Sound
import io.github.superfive666.catanisland.data.net.EventType
import io.github.superfive666.catanisland.data.net.WsGameState

/** [sound] at [rate], due [atMs] after the push that caused it arrived. */
data class Cue(val sound: Sound, val atMs: Long, val rate: Float = 1f)

/**
 * The sounds one live push makes (events are animation hooks, like the production show; a catch-up never sounds).
 * Each kind sounds once per push, timed with what the table draws:
 *
 * - the dice from the push's arrival, as the throw starts; they settle as the dice art lands;
 * - one harvest note per earning seat of [harvest], as its row of the tally is dealt (from [HARVEST_DEAL_MS],
 *   [HARVEST_STAGGER_MS] apart), stepping up a pentatonic scale; a seven or a dry roll has none;
 * - a piece set down (road, settlement, city, in setup or bought), a trade going through (player or bank), a knight,
 *   or the robber moving (a knight's own push already has its call);
 * - the end of the game: victory if `you` won, defeat otherwise.
 */
fun cuesOf(state: WsGameState, harvest: Harvest?): List<Cue> {
    val types = state.events.mapTo(mutableSetOf()) { it.type }
    val cues = mutableListOf<Cue>()
    if (EventType.DICE_ROLLED in types) cues += Cue(Sound.DICE, 0)
    harvest?.grants?.take(HARVEST_SCALE.size)?.indices?.forEach { i ->
        cues += Cue(Sound.HARVEST, HARVEST_DEAL_MS + i * HARVEST_STAGGER_MS, HARVEST_SCALE[i])
    }
    if (types.any { it in BUILT }) cues += Cue(Sound.BUILD, 0)
    if (EventType.TRADE_CONFIRMED in types || EventType.BANK_TRADED in types) cues += Cue(Sound.TRADE, 0)
    when {
        EventType.KNIGHT_PLAYED in types -> cues += Cue(Sound.KNIGHT, 0)
        EventType.ROBBER_MOVED in types -> cues += Cue(Sound.ROBBER, 0)
    }
    if (EventType.GAME_OVER in types) {
        val won = state.view.winnerSeat == state.view.you
        cues += Cue(if (won) Sound.VICTORY else Sound.DEFEAT, GAME_OVER_DELAY_MS)
    }
    return cues
}

private val BUILT = setOf(
    EventType.SETTLEMENT_PLACED,
    EventType.SETTLEMENT_BUILT,
    EventType.CITY_BUILT,
    EventType.ROAD_PLACED,
    EventType.ROAD_BUILT,
)

/** Rates of the harvest notes, one per earning seat in turn order: root, second, third, fifth. */
private val HARVEST_SCALE = listOf(1f, 9f / 8f, 5f / 4f, 3f / 2f)

/** The winning piece's own sound first, then the result as the results screen takes over. */
private const val GAME_OVER_DELAY_MS = 250L

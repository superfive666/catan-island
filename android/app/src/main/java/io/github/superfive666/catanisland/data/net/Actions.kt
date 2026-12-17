package io.github.superfive666.catanisland.data.net

import kotlinx.serialization.SerialName
import kotlinx.serialization.Serializable

/**
 * `Action` (client -> server): one variant per action type, discriminated by `type`. No variant has a field for the
 * acting seat, the dice or the steal index; the server derives or draws them (GAME-RULES §13), so the client has
 * nowhere to put them. Which action is legal now, with which targets, is `GameView.legal_actions`.
 */
@Serializable
sealed interface Action

/** `{expected_version, action}`: [expectedVersion] is the `version` of the view the player acted on. */
@Serializable
data class ActionRequest(@SerialName("expected_version") val expectedVersion: Int, val action: Action)

@Serializable
@SerialName("roll")
data object Roll : Action

@Serializable
@SerialName("end_turn")
data object EndTurn : Action

@Serializable
@SerialName("buy_dev_card")
data object BuyDevCard : Action

@Serializable
@SerialName("play_knight")
data object PlayKnight : Action

@Serializable
@SerialName("play_road_building")
data object PlayRoadBuilding : Action

@Serializable
@SerialName("cancel_trade")
data object CancelTrade : Action

/** Setup settlement (GAME-RULES §1). */
@Serializable
@SerialName("place_settlement")
data class PlaceSettlement(val vertex: Int) : Action

@Serializable
@SerialName("build_settlement")
data class BuildSettlement(val vertex: Int) : Action

@Serializable
@SerialName("build_city")
data class BuildCity(val vertex: Int) : Action

/** Setup road (GAME-RULES §1). */
@Serializable
@SerialName("place_road")
data class PlaceRoad(val edge: Int) : Action

/** A paid road, or a free one in phase road_building. */
@Serializable
@SerialName("build_road")
data class BuildRoad(val edge: Int) : Action

/** Exactly `legal_actions[discard].discard_count` held cards. */
@Serializable
@SerialName("discard")
data class Discard(val cards: ResourceCounts) : Action

/** [victim] is one of the target's victims, or -1 when it lists none. */
@Serializable
@SerialName("move_robber")
data class MoveRobber(val hex: Int, val victim: Int) : Action

@Serializable
@SerialName("play_monopoly")
data class PlayMonopoly(val resource: Resource) : Action

/** Take one [a] and one [b] from the supply; [a] = [b] is allowed. */
@Serializable
@SerialName("play_invention")
data class PlayInvention(val a: Resource, val b: Resource) : Action

/** Pay the rate of [give] for one [get]. */
@Serializable
@SerialName("bank_trade")
data class BankTrade(val give: Resource, val get: Resource) : Action

/** An offer to every other seat; [give] and [get] are the proposer's sides. */
@Serializable
@SerialName("propose_trade")
data class ProposeTrade(val give: ResourceCounts, val get: ResourceCounts) : Action

/** `RespondTradeAction.response`. */
@Serializable(with = TradeAnswerSerializer::class)
enum class TradeAnswer(override val wire: String) : WireEnum {
    ACCEPT("accept"),
    REJECT("reject"),
    COUNTER("counter"),
    UNKNOWN(""),
}

object TradeAnswerSerializer : TolerantEnumSerializer<TradeAnswer>(
    "TradeAnswer",
    TradeAnswer.entries,
    TradeAnswer.UNKNOWN,
)

/**
 * A responder's answer to the open offer. `accept`/`reject` carry no terms; `counter` carries both [give] and
 * [get], written from the **proposer's** side.
 */
@Serializable
@SerialName("respond_trade")
data class RespondTrade(val response: TradeAnswer, val give: ResourceCounts? = null, val get: ResourceCounts? = null) :
    Action {
    companion object {
        val Accept = RespondTrade(TradeAnswer.ACCEPT)
        val Reject = RespondTrade(TradeAnswer.REJECT)

        /** A counter-offer, terms from the proposer's side. */
        fun counter(give: ResourceCounts, get: ResourceCounts) = RespondTrade(TradeAnswer.COUNTER, give, get)
    }
}

/** Take the terms of responder [seat] (the counterparty, never the actor). */
@Serializable
@SerialName("confirm_trade")
data class ConfirmTrade(val seat: Int) : Action

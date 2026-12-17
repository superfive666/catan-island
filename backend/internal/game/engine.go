package game

import "errors"

// Code is a stable error code from GAME-RULES §14; the HTTP layer maps it to the contract's ErrorCode.
type Code string

// Error codes (GAME-RULES §14).
const (
	CodeNotYourTurn           Code = "not_your_turn"
	CodeIllegalAction         Code = "illegal_action"
	CodeInvalidLayout         Code = "invalid_layout"
	CodeInvalidDice           Code = "invalid_dice"
	CodeInvalidRandom         Code = "invalid_random"
	CodeInvalidPlacement      Code = "invalid_placement"
	CodeInsufficientResources Code = "insufficient_resources"
	CodeSupplyEmpty           Code = "supply_empty"
	CodeNoPieces              Code = "no_pieces"
	CodeDeckEmpty             Code = "deck_empty"
	CodeDevLimit              Code = "dev_limit"
	CodeInvalidDiscard        Code = "invalid_discard"
	CodeInvalidRobberHex      Code = "invalid_robber_hex"
	CodeInvalidVictim         Code = "invalid_victim"
	CodeInvalidTrade          Code = "invalid_trade"
	CodeTradeLimit            Code = "trade_limit"
)

// Error is a rule violation. Every Error leaves the state unchanged.
type Error struct {
	Code Code
	Msg  string
}

func (e *Error) Error() string { return string(e.Code) + ": " + e.Msg }

// ErrNotImplemented is returned by the engine entry points until wp/backend implements the rules.
var ErrNotImplemented = errors.New("game engine not implemented yet")

// NewGame validates the server-drawn inputs and returns the initial state in setup_settlement.
func NewGame(cfg Config, turnOrder []int, layout BoardLayout, devDeck []DevCard) (State, error) {
	_, _, _, _ = cfg, turnOrder, layout, devDeck
	return State{}, ErrNotImplemented
}

// Apply applies a to s and returns the new state and its events; s is never mutated.
func Apply(s State, a Action) (State, []Event, error) {
	_ = a
	return s, nil, ErrNotImplemented
}

// LegalActions lists what seat may do in s right now, in any phase.
func LegalActions(s State, seat int) []LegalAction {
	_, _ = s, seat
	return nil
}

// ViewFor returns seat's view of s with hidden information removed.
func ViewFor(s State, seat int) View {
	return View{You: seat, Phase: s.Phase, Round: s.Round, CurrentSeat: s.CurrentSeat,
		LegalActions: LegalActions(s, seat)}
}

package game

import (
	"errors"
	"fmt"
)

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

// ErrInvalidInit is returned by NewGame for a config, turn order or deck the server should never have drawn. A
// bad layout is a rule error instead (CodeInvalidLayout, GAME-RULES §2.2).
var ErrInvalidInit = errors.New("invalid game init")

// ErrorCode returns err's rule code, or "" when err is not a rule *Error.
func ErrorCode(err error) Code {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// fail builds a rule error.
func fail(c Code, format string, args ...any) error {
	return &Error{Code: c, Msg: fmt.Sprintf(format, args...)}
}

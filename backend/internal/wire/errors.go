package wire

import (
	"net/http"

	"github.com/superfive666/catan-island/backend/internal/game"
)

// Contract error codes the action route adds on top of the engine's (contracts ErrorCode).
const (
	CodeInvalidArgument = "invalid_argument"
	CodeVersionConflict = "version_conflict"
	CodeInternal        = "internal"
)

// ActionError maps an engine rule code to the HTTP status and contract code of the action route
// (docs/ARCHITECTURE.md §5): not_your_turn is 403 and every other rule a player can break is 422 with its own code.
// The guards only server-drawn data can trip (invalid_layout, invalid_dice, invalid_random) are server bugs, so
// they and any unknown code are 500 internal (fail closed).
func ActionError(c game.Code) (int, string) {
	switch {
	case c == game.CodeNotYourTurn:
		return http.StatusForbidden, string(c)
	case !playerCodes[c]:
		return http.StatusInternalServerError, CodeInternal
	}
	return http.StatusUnprocessableEntity, string(c)
}

// playerCodes are the GAME-RULES §14 codes a player's own action can cause.
var playerCodes = map[game.Code]bool{
	game.CodeIllegalAction: true, game.CodeInvalidPlacement: true, game.CodeInsufficientResources: true,
	game.CodeSupplyEmpty: true, game.CodeNoPieces: true, game.CodeDeckEmpty: true, game.CodeDevLimit: true,
	game.CodeInvalidDiscard: true, game.CodeInvalidRobberHex: true, game.CodeInvalidVictim: true,
	game.CodeInvalidTrade: true, game.CodeTradeLimit: true,
}

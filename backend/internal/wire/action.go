// Package wire holds the client-facing JSON forms of contracts/openapi.yaml that differ from the engine's own
// types: the action a client submits, the game view the room decorates and pushes, the timer, and the mapping of
// engine error codes to HTTP. Everything else the engine marshals (events, board, legal actions) is already the wire
// form. It imports only game, so room and httpapi can both build on it.
package wire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/superfive666/catan-island/backend/internal/game"
)

// ErrInvalidAction is returned for an action that breaks the contract's Action schema; the HTTP layer answers it
// with 400 invalid_argument before the engine sees anything.
var ErrInvalidAction = errors.New("invalid action")

// maxTradeCount bounds every count a client may send (contracts ResourceCounts: 1-19).
const maxTradeCount = 19

// Action is one move as a client sends it (contracts Action). It has no seat, no dice and no steal index: the
// server derives the seat from the session and draws the dice and the steal index from crypto/rand, so the wire
// form has nowhere to put them. Give and Get are a Resource for bank_trade and ResourceCounts otherwise.
type Action struct {
	Type     game.ActionType `json:"type"`
	Vertex   *int            `json:"vertex,omitempty"`
	Edge     *int            `json:"edge,omitempty"`
	Hex      *int            `json:"hex,omitempty"`
	Victim   *int            `json:"victim,omitempty"`
	Seat     *int            `json:"seat,omitempty"` // confirm_trade: the responder to trade with
	Resource game.Resource   `json:"resource,omitempty"`
	A        game.Resource   `json:"a,omitempty"`
	B        game.Resource   `json:"b,omitempty"`
	Response string          `json:"response,omitempty"`
	Cards    game.Counts     `json:"cards,omitempty"`
	Give     json.RawMessage `json:"give,omitempty"`
	Get      json.RawMessage `json:"get,omitempty"`
}

// ActionRequest is the body of POST /api/v1/rooms/{number}/game/actions.
type ActionRequest struct {
	ExpectedVersion *int    `json:"expected_version"`
	Action          *Action `json:"action"`
}

// DecodeActionRequest strictly parses a request body: unknown fields (a seat, dice, a steal index) and missing or
// out-of-range fields fail with ErrInvalidAction. It returns the expected version and the action for seat, with
// Dice and StealIndex still zero for the room to draw.
func DecodeActionRequest(body []byte, seat int) (int, game.Action, error) {
	var req ActionRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.More() {
		return 0, game.Action{}, fmt.Errorf("%w: malformed body", ErrInvalidAction)
	}
	if req.ExpectedVersion == nil || *req.ExpectedVersion < 0 || req.Action == nil {
		return 0, game.Action{}, fmt.Errorf("%w: expected_version and action are required", ErrInvalidAction)
	}
	a, err := req.Action.ToEngine(seat)
	return *req.ExpectedVersion, a, err
}

// ToEngine checks a against its variant of the contract and returns the engine action for seat. Range checks
// mirror the schema (ids, counts 1-19, known resources); the rules themselves are the engine's.
func (a Action) ToEngine(seat int) (game.Action, error) {
	out := game.Action{Type: a.Type, Seat: seat}
	var ok bool
	switch a.Type {
	case game.ActRoll, game.ActEndTurn, game.ActBuyDevCard, game.ActPlayKnight, game.ActPlayRoadBuilding,
		game.ActCancelTrade:
		ok = a.only()
	case game.ActPlaceSettlement, game.ActBuildSettlement, game.ActBuildCity:
		out.Vertex, ok = in(a.Vertex, 0, game.NumVertices-1)
		ok = ok && a.only("vertex")
	case game.ActPlaceRoad, game.ActBuildRoad:
		out.Edge, ok = in(a.Edge, 0, game.NumEdges-1)
		ok = ok && a.only("edge")
	case game.ActDiscard:
		out.Cards, ok = a.Cards, validCounts(a.Cards) && a.only("cards")
	case game.ActMoveRobber:
		var okHex, okVictim bool
		out.Hex, okHex = in(a.Hex, 0, game.NumHexes-1)
		out.Victim, okVictim = in(a.Victim, -1, 3)
		ok = okHex && okVictim && a.only("hex", "victim")
	case game.ActPlayMonopoly:
		out.Resource, ok = a.Resource, known(a.Resource) && a.only("resource")
	case game.ActPlayInvention:
		out.A, out.B, ok = a.A, a.B, known(a.A) && known(a.B) && a.only("a", "b")
	case game.ActBankTrade:
		ok = decodeStrict(a.Give, &out.GiveOne) && decodeStrict(a.Get, &out.GetOne) && known(out.GiveOne) &&
			known(out.GetOne) && a.only("give", "get")
	case game.ActProposeTrade:
		out.Give, out.Get, ok = a.counts()
		ok = ok && a.only("give", "get")
	case game.ActRespondTrade:
		out.Response = a.Response
		switch a.Response {
		case game.RespAccept, game.RespReject:
			ok = a.only("response")
		case game.RespCounter:
			out.Give, out.Get, ok = a.counts()
			ok = ok && a.only("response", "give", "get")
		}
	case game.ActConfirmTrade:
		out.Target, ok = in(a.Seat, 0, 3)
		ok = ok && a.only("seat")
	}
	if !ok {
		return game.Action{}, fmt.Errorf("%w: %q does not match its schema", ErrInvalidAction, a.Type)
	}
	return out, nil
}

// only reports whether a sets no field besides type and the named ones.
func (a Action) only(fields ...string) bool {
	set := map[string]bool{
		"vertex": a.Vertex != nil, "edge": a.Edge != nil, "hex": a.Hex != nil, "victim": a.Victim != nil,
		"seat": a.Seat != nil, "resource": a.Resource != "", "a": a.A != "", "b": a.B != "",
		"response": a.Response != "", "cards": a.Cards != nil, "give": a.Give != nil, "get": a.Get != nil,
	}
	for _, f := range fields {
		delete(set, f)
	}
	for _, isSet := range set {
		if isSet {
			return false
		}
	}
	return true
}

// counts decodes both trade sides as ResourceCounts.
func (a Action) counts() (game.Counts, game.Counts, bool) {
	var give, get game.Counts
	ok := decodeStrict(a.Give, &give) && decodeStrict(a.Get, &get) && validCounts(give) && validCounts(get)
	return give, get, ok
}

func in(p *int, lo, hi int) (int, bool) {
	if p == nil || *p < lo || *p > hi {
		return 0, false
	}
	return *p, true
}

func known(r game.Resource) bool {
	for _, x := range game.Resources {
		if r == x {
			return true
		}
	}
	return false
}

// validCounts: at least one resource, every listed resource known with a count of 1-19.
func validCounts(c game.Counts) bool {
	if len(c) == 0 {
		return false
	}
	for r, n := range c {
		if !known(r) || n < 1 || n > maxTradeCount {
			return false
		}
	}
	return true
}

func decodeStrict(raw json.RawMessage, v any) bool {
	if raw == nil {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(v) == nil
}

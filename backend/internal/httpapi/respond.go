package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"

	"github.com/superfive666/catan-island/backend/internal/auth"
	"github.com/superfive666/catan-island/backend/internal/game"
	"github.com/superfive666/catan-island/backend/internal/room"
	"github.com/superfive666/catan-island/backend/internal/wire"
)

// maxBodyBytes caps every JSON request body (SECURITY.md §3 input validation).
const maxBodyBytes = 16 << 10

// apiError is a client-facing error: a contract ErrorCode, its HTTP status and a fixed message.
type apiError struct {
	status  int
	code    string
	message string
}

func (e apiError) Error() string { return e.code + ": " + e.message }

func badRequest(format string, args ...any) apiError {
	return apiError{http.StatusBadRequest, wire.CodeInvalidArgument, fmt.Sprintf(format, args...)}
}

var (
	errNotFound        = apiError{http.StatusNotFound, "not_found", "not found"}
	errUnauthenticated = apiError{http.StatusUnauthorized, "unauthenticated", "missing or invalid session"}
	errRateLimited     = apiError{http.StatusTooManyRequests, "rate_limited", "too many requests"}
	errInternal        = apiError{http.StatusInternalServerError, wire.CodeInternal, "internal error"}
	errUnavailable     = apiError{http.StatusServiceUnavailable, "unavailable", "try again later"}
)

// domainErrors maps service errors to contract errors. Messages are fixed strings, never err.Error(), so
// internals (SQL, paths, other users) cannot leak.
var domainErrors = []struct {
	err error
	api apiError
}{
	{room.ErrNotFound, apiError{http.StatusNotFound, "not_found", "room not found"}},
	{room.ErrAlreadyInRoom, apiError{http.StatusConflict, "already_in_room", "you are already in an active room"}},
	{room.ErrRoomFull, apiError{http.StatusConflict, "room_full", "room is full"}},
	{room.ErrRoomNotOpen, apiError{http.StatusConflict, "room_not_open", "room is not open"}},
	{room.ErrVersionConflict, apiError{http.StatusConflict, wire.CodeVersionConflict,
		"the game has moved on; refresh and retry"}},
	{room.ErrForbidden, apiError{http.StatusForbidden, "forbidden", "only the room owner can do this"}},
	{room.ErrWrongPassword, apiError{http.StatusForbidden, "wrong_password", "wrong room password"}},
	{room.ErrRateLimited, errRateLimited},
	{room.ErrInvalidArgument, badRequest("invalid room settings")},
	{room.ErrUnavailable, errUnavailable},
	{wire.ErrInvalidAction, badRequest("the action does not match the contract")},
	{auth.ErrUnauthenticated, errUnauthenticated},
	{auth.ErrDevLoginDisabled, errNotFound},
	{auth.ErrBanned, apiError{http.StatusForbidden, "forbidden", "account suspended"}},
}

func toAPIError(err error) apiError {
	var ae apiError
	if errors.As(err, &ae) {
		return ae
	}
	if errors.Is(err, auth.ErrInvalidArgument) {
		return badRequest("%s", err.Error()) // auth validation messages are written for clients (field rules only)
	}
	if code := game.ErrorCode(err); code != "" {
		status, c := wire.ActionError(code)
		if status == http.StatusInternalServerError {
			return errInternal // server-drawn data tripped an engine guard: a bug, logged by writeError
		}
		return apiError{status, c, "the action breaks a game rule: " + c}
	}
	for _, d := range domainErrors {
		if errors.Is(err, d.err) {
			return d.api
		}
	}
	return errInternal
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError responds with the contract's {"error":{"code","message"}}; unexpected errors are logged and answered
// as internal.
func writeError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	ae := toAPIError(err)
	if log != nil {
		switch {
		case errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
			log.Info("request abandoned", "request_id", requestID(r), "method", r.Method, "path", r.URL.Path)
		case ae.status >= http.StatusInternalServerError:
			log.Error("request failed", "request_id", requestID(r), "method", r.Method, "path", r.URL.Path,
				"err", err)
		}
	}
	writeJSON(w, ae.status, map[string]any{"error": map[string]string{"code": ae.code, "message": ae.message}})
}

// readBody reads at most maxBodyBytes of the request body.
func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		return nil, badRequest("request body too large")
	}
	if err != nil {
		return nil, badRequest("unreadable request body")
	}
	return b, nil
}

// decodeJSON reads exactly one JSON value of at most maxBodyBytes into v, rejecting unknown fields. An empty body
// is accepted as {} when allowEmpty is set.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any, allowEmpty bool) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		var tooBig *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF) && allowEmpty:
			return nil
		case errors.As(err, &tooBig):
			return badRequest("request body too large")
		default:
			return badRequest("malformed JSON body")
		}
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return badRequest("request body must be a single JSON value")
	}
	return nil
}

package adminapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/superfive666/catan-island/backend/internal/admin"
)

// maxBodyBytes caps every JSON request body, as on the public listener.
const maxBodyBytes = 16 << 10

// apiError is a client-facing error: a contract ErrorCode, its status and a fixed message (never err.Error()).
type apiError struct {
	status  int
	code    string
	message string
}

func (e apiError) Error() string { return e.code + ": " + e.message }

func badRequest(msg string) apiError { return apiError{http.StatusBadRequest, "invalid_argument", msg} }

var (
	errNotFound        = apiError{http.StatusNotFound, "not_found", "not found"}
	errUnauthenticated = apiError{http.StatusUnauthorized, "unauthenticated", "missing or invalid admin session"}
	errWrongPassword   = apiError{http.StatusUnauthorized, "unauthenticated", "wrong password"}
	errPeerForbidden   = apiError{http.StatusForbidden, "forbidden", "admin access is not allowed from this address"}
	errCrossOrigin     = apiError{http.StatusForbidden, "forbidden", "cross-origin request refused"}
	errRateLimited     = apiError{http.StatusTooManyRequests, "rate_limited", "too many requests"}
	errLocked          = apiError{http.StatusTooManyRequests, "rate_limited",
		"too many failed sign-ins; admin login is locked for a while"}
	errInternal   = apiError{http.StatusInternalServerError, "internal", "internal error"}
	errSlowReport = apiError{http.StatusServiceUnavailable, "unavailable", "report took too long; narrow the range"}
)

// toAPIError maps service errors to contract errors with fixed messages.
func toAPIError(err error) apiError {
	var ae apiError
	switch {
	case errors.As(err, &ae):
		return ae
	case errors.Is(err, admin.ErrInvalidArgument):
		return badRequest(invalidMessage(err))
	case errors.Is(err, admin.ErrNotFound):
		return errNotFound
	case errors.Is(err, admin.ErrUnauthenticated):
		return errUnauthenticated
	case errors.Is(err, admin.ErrLocked):
		return errLocked
	case errors.Is(err, admin.ErrRateLimited):
		return errRateLimited
	case errors.Is(err, admin.ErrUnavailable), errors.Is(err, context.DeadlineExceeded):
		return errSlowReport
	}
	return errInternal
}

// invalidMessage keeps the service's validation message (written for clients: field rules only).
func invalidMessage(err error) string {
	msg := err.Error()
	if len(msg) > 120 {
		return "invalid request"
	}
	return msg
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError answers {"error":{"code","message"}}; unexpected errors are logged and answered as internal.
func writeError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	ae := toAPIError(err)
	if log != nil && ae.status >= http.StatusInternalServerError {
		log.Error("admin request failed", "request_id", requestID(r), "method", r.Method, "route", r.Pattern,
			"err", err)
	}
	writeJSON(w, ae.status, map[string]any{"error": map[string]string{"code": ae.code, "message": ae.message}})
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

package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/apperr"
	"github.com/Ganesh-Chavhan96/todo-golang/internal/platform/log"
)

// MaxBodyBytes is the largest request body that DecodeJSON accepts.
const MaxBodyBytes = 64 << 10

// DecodeJSON reads the request body, a single JSON value with no unknown
// fields, into dst. The error is an *apperr.Error for WriteError.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return invalidBody("Content-Type", "must be application/json", err)
	}

	// The whole body is read first, so that one over the limit is always 413,
	// whatever else is wrong with it.
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxBodyBytes))
	if err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			return apperr.PayloadTooLarge("the request body is too large")
		}
		return invalidBody("body", "could not be read", err)
	}
	switch string(bytes.TrimSpace(body)) {
	case "", "null":
		return invalidBody("body", "is required", nil)
	}

	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return decodeError(err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return invalidBody("body", "must be a single JSON value", err)
	}
	return nil
}

func decodeError(err error) error {
	if _, ok := errors.AsType[*json.InvalidUnmarshalError](err); ok {
		return apperr.Internal(err) // dst isn't a pointer
	}
	if typeErr, ok := errors.AsType[*json.UnmarshalTypeError](err); ok {
		field := typeErr.Field
		if field == "" {
			field = "body"
		}
		return invalidBody(field, "has the wrong type", err)
	}
	// encoding/json has no error type for an unknown field.
	if quoted, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
		return invalidBody(strings.Trim(quoted, `"`), "is not a known field", err)
	}
	return invalidBody("body", "must be valid JSON", err)
}

func invalidBody(field, issue string, cause error) error {
	e := apperr.ValidationFailed("the request is invalid", apperr.Detail{Field: field, Issue: issue})
	e.Err = cause
	return e
}

// WriteJSON writes v as a JSON response with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		slog.Default().Error("encode response", "error", err.Error())
		status = http.StatusInternalServerError
		body, _ = json.Marshal(apperr.Internal(err).Body(w.Header().Get(RequestIDHeader)))
	}
	writeBody(w, status, body)
}

func writeBody(w http.ResponseWriter, status int, body []byte) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// A failed write means the client is gone.
	_, _ = w.Write(append(body, '\n'))
}

// StatusClientClosedRequest is the status that the access log and the metrics
// record for a request whose client went away. It isn't part of the API.
const StatusClientClosedRequest = 499

// WriteError writes err as the error response of the API. An error that isn't
// an *apperr.Error is a 500 internal error, except that an expired deadline is
// 503 unavailable; see apperr.From. The cause of a 5xx is logged and never
// sent.
//
// If err is a canceled context because the client went away, there is nobody to
// answer: the status is StatusClientClosedRequest, with no body and no error
// log.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, context.Canceled) && errors.Is(r.Context().Err(), context.Canceled) {
		w.WriteHeader(StatusClientClosedRequest)
		return
	}
	e := apperr.From(err)
	if e == nil {
		e = apperr.Internal(nil)
	}
	if e.Status >= http.StatusInternalServerError {
		logger(r.Context()).Error("request failed",
			"method", r.Method, "path", r.URL.Path, "code", e.Status, "error", e.Error())
	}
	writeAppError(r.Context(), w, e)
}

func writeAppError(ctx context.Context, w http.ResponseWriter, e *apperr.Error) {
	// Marshalling a Response, which is only strings, can't fail.
	body, _ := json.Marshal(e.Body(log.RequestID(ctx)))
	writeBody(w, e.Status, body)
}

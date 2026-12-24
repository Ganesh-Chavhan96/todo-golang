// Package apperr defines the application error type shared by both services,
// with the codes and statuses of the API error contract. It does not write
// HTTP responses.
package apperr

import (
	"context"
	"errors"
	"net/http"
)

// Code is a machine-readable error code of the API.
type Code string

// The error codes of the API.
const (
	CodeValidationFailed Code = "validation_failed"
	CodeUnauthenticated  Code = "unauthenticated"
	CodeForbidden        Code = "forbidden"
	CodeNotFound         Code = "not_found"
	CodeMethodNotAllowed Code = "method_not_allowed"
	CodeConflict         Code = "conflict"
	CodePayloadTooLarge  Code = "payload_too_large"
	CodeInvalidCursor    Code = "invalid_cursor"
	CodeRateLimited      Code = "rate_limited"
	CodeUnavailable      Code = "unavailable"
	CodeInternal         Code = "internal"
)

const internalMessage = "internal server error"

// Detail describes what is wrong with one field of a request.
type Detail struct {
	Field string `json:"field"`
	Issue string `json:"issue"`
}

// Error is an application error. Code, Status, Message and Details are shown to
// clients. Err is the underlying cause, which is only for logs.
type Error struct {
	Code    Code
	Status  int
	Message string
	Details []Detail
	Err     error
}

// Error returns the code, message and cause. It is meant for logs, not clients.
func (e *Error) Error() string {
	s := string(e.Code) + ": " + e.Message
	if e.Err != nil {
		s += ": " + e.Err.Error()
	}
	return s
}

// Unwrap returns the underlying cause.
func (e *Error) Unwrap() error { return e.Err }

// Response is the JSON body of an error response.
type Response struct {
	Error ResponseError `json:"error"`
}

// ResponseError is the content of a Response.
type ResponseError struct {
	Code      Code     `json:"code"`
	Message   string   `json:"message"`
	RequestID string   `json:"request_id"`
	Details   []Detail `json:"details"`
}

// Body returns the response body for e. Details is never nil, so it marshals
// to [] when empty.
func (e *Error) Body(requestID string) Response {
	return Response{Error: ResponseError{
		Code:      e.Code,
		Message:   e.Message,
		RequestID: requestID,
		Details:   append([]Detail{}, e.Details...),
	}}
}

// From returns the *Error in err's chain. An expired deadline, whether bare or
// the cause of an internal error, becomes an unavailable error. Any other error
// becomes an internal error with a generic message. Both keep err as the cause.
// From(nil) is nil.
func From(err error) *Error {
	if err == nil {
		return nil
	}
	e, ok := errors.AsType[*Error](err)
	if ok && e.Code != CodeInternal {
		return e
	}
	if errors.Is(err, context.DeadlineExceeded) {
		u := Unavailable("try again later")
		u.Err = err
		return u
	}
	if ok {
		return e
	}
	return Internal(err)
}

// ValidationFailed returns a 400 validation_failed error.
func ValidationFailed(message string, details ...Detail) *Error {
	return &Error{Code: CodeValidationFailed, Status: http.StatusBadRequest, Message: message, Details: details}
}

// Unauthenticated returns a 401 unauthenticated error.
func Unauthenticated(message string) *Error {
	return &Error{Code: CodeUnauthenticated, Status: http.StatusUnauthorized, Message: message}
}

// Forbidden returns a 403 forbidden error.
func Forbidden(message string) *Error {
	return &Error{Code: CodeForbidden, Status: http.StatusForbidden, Message: message}
}

// NotFound returns a 404 not_found error.
func NotFound(message string) *Error {
	return &Error{Code: CodeNotFound, Status: http.StatusNotFound, Message: message}
}

// MethodNotAllowed returns a 405 method_not_allowed error. The response also
// needs an Allow header.
func MethodNotAllowed(message string) *Error {
	return &Error{Code: CodeMethodNotAllowed, Status: http.StatusMethodNotAllowed, Message: message}
}

// Conflict returns a 409 conflict error.
func Conflict(message string) *Error {
	return &Error{Code: CodeConflict, Status: http.StatusConflict, Message: message}
}

// PayloadTooLarge returns a 413 payload_too_large error.
func PayloadTooLarge(message string) *Error {
	return &Error{Code: CodePayloadTooLarge, Status: http.StatusRequestEntityTooLarge, Message: message}
}

// InvalidCursor returns a 400 invalid_cursor error.
func InvalidCursor(message string) *Error {
	return &Error{Code: CodeInvalidCursor, Status: http.StatusBadRequest, Message: message}
}

// RateLimited returns a 429 rate_limited error.
func RateLimited(message string) *Error {
	return &Error{Code: CodeRateLimited, Status: http.StatusTooManyRequests, Message: message}
}

// Unavailable returns a 503 unavailable error.
func Unavailable(message string) *Error {
	return &Error{Code: CodeUnavailable, Status: http.StatusServiceUnavailable, Message: message}
}

// Internal returns a 500 internal error with a generic message. cause is kept
// for logs and may be nil.
func Internal(cause error) *Error {
	return &Error{Code: CodeInternal, Status: http.StatusInternalServerError, Message: internalMessage, Err: cause}
}

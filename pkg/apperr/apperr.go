package apperr

import (
	"errors"
	"fmt"
)

// Code is a stable machine-readable error code for API clients.
type Code string

const (
	CodeUnauthorized      Code = "unauthorized"
	CodeForbidden         Code = "forbidden"
	CodeNotFound          Code = "not_found"
	CodeConflict          Code = "conflict"
	CodeValidationFailed  Code = "validation_failed"
	CodeInternal          Code = "internal"
	CodeUnavailable       Code = "unavailable"
	CodeIdempotencyConflict Code = "idempotency_conflict"
)

// Error is the shared application error shape.
type Error struct {
	Code      Code              `json:"code"`
	Message   string            `json:"message"`
	Retryable bool              `json:"retryable"`
	Details   []FieldIssue      `json:"details,omitempty"`
	Meta      map[string]string `json:"meta,omitempty"`
	cause     error
}

// FieldIssue describes a single validation problem.
type FieldIssue struct {
	Field string `json:"field"`
	Issue string `json:"issue"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *Error) Unwrap() error { return e.cause }

// New constructs an Error.
func New(code Code, message string, retryable bool) *Error {
	return &Error{Code: code, Message: message, Retryable: retryable}
}

func NotFound(resource string) *Error {
	return New(CodeNotFound, resource+" not found", false)
}

func Unauthorized(msg string) *Error {
	if msg == "" {
		msg = "authentication required"
	}
	return New(CodeUnauthorized, msg, false)
}

func Forbidden(msg string) *Error {
	if msg == "" {
		msg = "insufficient permissions"
	}
	return New(CodeForbidden, msg, false)
}

func Conflict(msg string) *Error {
	if msg == "" {
		msg = "conflict"
	}
	return New(CodeConflict, msg, false)
}

func Validation(msg string, details ...FieldIssue) *Error {
	return &Error{
		Code:      CodeValidationFailed,
		Message:   msg,
		Retryable: false,
		Details:   details,
	}
}

func Internal(msg string, cause error) *Error {
	return &Error{
		Code:      CodeInternal,
		Message:   msg,
		Retryable: true,
		cause:     cause,
	}
}

func Unavailable(msg string) *Error {
	if msg == "" {
		msg = "service unavailable"
	}
	return New(CodeUnavailable, msg, true)
}

func IsUnavailable(err error) bool {
	var ae *Error
	return errors.As(err, &ae) && ae.Code == CodeUnavailable
}

func IsNotFound(err error) bool {
	var ae *Error
	return errors.As(err, &ae) && ae.Code == CodeNotFound
}

// Envelope is the JSON error response body.
type Envelope struct {
	Error *Error `json:"error"`
}

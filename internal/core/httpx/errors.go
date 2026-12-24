package httpx

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
)

// Code is the machine-readable error_code (api_contract_v2 §0.2).
type Code string

const (
	CodeBadRequest          Code = "BAD_REQUEST"
	CodeUnauthenticated     Code = "UNAUTHENTICATED"
	CodeTokenExpired        Code = "TOKEN_EXPIRED"
	CodeInvalidCredentials  Code = "INVALID_CREDENTIALS"
	CodeSubscriptionExpired Code = "SUBSCRIPTION_EXPIRED"
	CodeForbidden           Code = "FORBIDDEN"
	CodeUserInactive        Code = "USER_INACTIVE"
	CodeClinicSuspended     Code = "CLINIC_SUSPENDED"
	CodeNotFound            Code = "NOT_FOUND"
	CodeConflict            Code = "CONFLICT"
	CodeSlotTaken           Code = "SLOT_TAKEN"
	CodePlanLimitReached    Code = "PLAN_LIMIT_REACHED"
	CodeValidation          Code = "VALIDATION_ERROR"
	CodeServer              Code = "SERVER_ERROR"
)

// Errors maps a field (dot path for nested: "address.city") to its messages.
type Errors map[string][]string

func (e Errors) Add(field, msg string) { e[field] = append(e[field], msg) }
func (e Errors) Has(field string) bool { return len(e[field]) > 0 }
func (e Errors) Any() bool             { return len(e) > 0 }

// Error is an API error: return it from services/handlers and Write renders it.
type Error struct {
	Status  int
	Code    Code
	Message string
	Fields  Errors
}

func (e *Error) Error() string { return fmt.Sprintf("%d %s: %s", e.Status, e.Code, e.Message) }

func NewError(status int, code Code, msg string) *Error {
	return &Error{Status: status, Code: code, Message: msg}
}

func BadRequest(msg string) *Error { return NewError(http.StatusBadRequest, CodeBadRequest, msg) }
func Unauthenticated(msg string) *Error {
	return NewError(http.StatusUnauthorized, CodeUnauthenticated, msg)
}
func Forbidden(msg string) *Error { return NewError(http.StatusForbidden, CodeForbidden, msg) }
func NotFound(msg string) *Error  { return NewError(http.StatusNotFound, CodeNotFound, msg) }
func Conflict(code Code, msg string) *Error {
	return NewError(http.StatusConflict, code, msg)
}

// Validation is a 422 with per-field messages.
func Validation(fields Errors) *Error {
	return &Error{Status: http.StatusUnprocessableEntity, Code: CodeValidation, Message: "validation failed", Fields: fields}
}

// FieldError is a 422 for a single field.
func FieldError(field, msg string) *Error {
	return Validation(Errors{field: {msg}})
}

// WriteError renders err. *Error is sent as is, database errors are mapped
// (see FromDB), anything else is logged and sent as a generic 500.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var e *Error
	if !errors.As(err, &e) {
		e = FromDB(err)
	}
	if e == nil {
		slog.ErrorContext(r.Context(), "unhandled error", "method", r.Method, "path", r.URL.Path, "err", err)
		e = NewError(http.StatusInternalServerError, CodeServer, "something went wrong")
	}
	WriteJSON(w, e.Status, errorBody{Success: false, Message: e.Message, ErrorCode: e.Code, Errors: e.Fields})
}

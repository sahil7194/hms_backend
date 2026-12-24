// Package httpx holds the HTTP conventions from api_contract_v2 §0:
// the {success, message, data} envelope, error codes, body decoding and list params.
package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

type successBody struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data"`
	Meta    *Meta  `json:"meta,omitempty"`
}

type errorBody struct {
	Success   bool   `json:"success"`
	Message   string `json:"message"`
	ErrorCode Code   `json:"error_code"`
	Errors    Errors `json:"errors,omitempty"`
}

// Meta is the pagination block of list responses.
type Meta struct {
	Page       int   `json:"page"`
	PerPage    int   `json:"per_page"`
	Total      int64 `json:"total"`
	TotalPages int64 `json:"total_pages"`
}

func NewMeta(page, perPage int, total int64) *Meta {
	pages := (total + int64(perPage) - 1) / int64(perPage)
	return &Meta{Page: page, PerPage: perPage, Total: total, TotalPages: pages}
}

func WriteJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		slog.Error("write response", "err", err)
	}
}

// OK writes 200 with data.
func OK(w http.ResponseWriter, message string, data any) {
	WriteJSON(w, http.StatusOK, successBody{Success: true, Message: message, Data: data})
}

// Created writes 201 with data.
func Created(w http.ResponseWriter, message string, data any) {
	WriteJSON(w, http.StatusCreated, successBody{Success: true, Message: message, Data: data})
}

// List writes a paginated list. A nil slice is still sent as [].
func List[T any](w http.ResponseWriter, message string, items []T, meta *Meta) {
	if items == nil {
		items = []T{}
	}
	WriteJSON(w, http.StatusOK, successBody{Success: true, Message: message, Data: items, Meta: meta})
}

// Handler is a controller method that returns its error instead of writing it.
type Handler func(w http.ResponseWriter, r *http.Request) error

// H adapts a Handler for router.Handle: a returned error goes through WriteError.
func H(fn Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			WriteError(w, r, err)
		}
	}
}

// WithMeta writes data plus an endpoint's own meta object, e.g. { "affected_appointments": 3 }.
func WithMeta(w http.ResponseWriter, status int, message string, data any, meta map[string]any) {
	WriteJSON(w, status, map[string]any{"success": true, "message": message, "data": data, "meta": meta})
}

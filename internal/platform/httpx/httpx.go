package httpx

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/ostoul/ostoul-api/pkg/apperr"
	"github.com/ostoul/ostoul-api/pkg/paging"
)

// WriteJSON writes a JSON response.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError maps application errors to HTTP responses.
func WriteError(w http.ResponseWriter, err error) {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		WriteJSON(w, statusFor(ae.Code), apperr.Envelope{Error: ae})
		return
	}
	WriteJSON(w, http.StatusInternalServerError, apperr.Envelope{
		Error: apperr.Internal("unexpected error", err),
	})
}

func statusFor(code apperr.Code) int {
	switch code {
	case apperr.CodeUnauthorized:
		return http.StatusUnauthorized
	case apperr.CodeForbidden:
		return http.StatusForbidden
	case apperr.CodeNotFound:
		return http.StatusNotFound
	case apperr.CodeConflict, apperr.CodeIdempotencyConflict:
		return http.StatusConflict
	case apperr.CodeValidationFailed:
		return http.StatusUnprocessableEntity
	case apperr.CodeUnavailable:
		return http.StatusServiceUnavailable
	default:
		return http.StatusInternalServerError
	}
}

// DecodeJSON decodes a JSON body into dest.
func DecodeJSON(r *http.Request, dest any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dest); err != nil {
		return apperr.Validation("invalid JSON body", apperr.FieldIssue{
			Field: "body",
			Issue: err.Error(),
		})
	}
	return nil
}

// PageParams reads standard list query params.
func PageParams(r *http.Request) paging.Params {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	size, _ := strconv.Atoi(q.Get("pageSize"))
	return paging.Params{
		Page:     page,
		PageSize: size,
		Query:    q.Get("q"),
		Sort:     q.Get("sort"),
	}.Normalize()
}

// TenantIDFromHeader reads X-Org-Id (placeholder tenant resolution).
func TenantIDFromHeader(r *http.Request) string {
	return r.Header.Get("X-Org-Id")
}

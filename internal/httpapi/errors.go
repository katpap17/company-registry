package httpapi

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/katpap17/company-registry/internal/company"
)

var errUnauthorized = errors.New("a valid token is required")

// problem is the body of every error response, in the standard format Problem
// Details (RFC 9457).
type problem struct {
	Title  string               `json:"title"`
	Status int                  `json:"status"`
	Code   string               `json:"code"`
	Detail string               `json:"detail,omitempty"`
	Errors []company.FieldError `json:"errors,omitempty"`
}

// writeError sends the response that belongs to err. An unexpected error is
// logged, and the client sees no details.
func writeError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	var p problem
	var validation company.ValidationError
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &validation):
		p = problem{Title: "Invalid request", Status: http.StatusBadRequest, Code: "validation_failed", Errors: validation.Fields}
	case errors.As(err, &tooLarge):
		p = problem{Title: "Body is too large", Status: http.StatusRequestEntityTooLarge, Code: "body_too_large"}
	case errors.Is(err, errInvalidRequest), errors.Is(err, company.ErrEmptyPatch):
		p = problem{Title: "Invalid request", Status: http.StatusBadRequest, Code: "invalid_request", Detail: err.Error()}
	case errors.Is(err, errUnsupportedMediaType):
		p = problem{Title: "Body must be sent as JSON", Status: http.StatusUnsupportedMediaType, Code: "unsupported_media_type"}
	case errors.Is(err, errUnauthorized):
		p = problem{Title: "A valid token is required", Status: http.StatusUnauthorized, Code: "unauthorized"}
	case errors.Is(err, company.ErrNotFound):
		p = problem{Title: "Company not found", Status: http.StatusNotFound, Code: "company_not_found"}
	case errors.Is(err, company.ErrNameTaken):
		p = problem{Title: "Name is taken", Status: http.StatusConflict, Code: "name_taken"}
	default:
		logger.Error("request failed", "request_id", requestID(r.Context()), "error", err)
		p = problem{Title: "Internal error", Status: http.StatusInternalServerError, Code: "internal_error"}
	}
	writeJSON(w, "application/problem+json", p.Status, p)
}

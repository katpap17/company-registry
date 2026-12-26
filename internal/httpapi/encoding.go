package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"

	"github.com/katpap17/company-registry/internal/company"
)

const maxBodySize = 64 * 1024

var (
	errInvalidRequest       = errors.New("invalid request")
	errUnsupportedMediaType = errors.New("the body must be sent as JSON")
	errUnauthorized         = errors.New("a valid token is required")
)

// readJSON reads the request body into target. It accepts exactly one JSON
// object, without unknown fields.
func readJSON(w http.ResponseWriter, r *http.Request, target any) error {
	mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	isPatch := r.Method == http.MethodPatch && mediaType == "application/merge-patch+json"
	if mediaType != "application/json" && !isPatch {
		return errUnsupportedMediaType
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodySize))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		// The text of this error has names from the Go code, so replace it. In a
		// patch, the field is not known.
		var wrongType *json.UnmarshalTypeError
		if errors.As(err, &wrongType) {
			if wrongType.Field == "" {
				return fmt.Errorf("%w: a value has the wrong type", errInvalidRequest)
			}
			return fmt.Errorf("%w: %s has the wrong type", errInvalidRequest, wrongType.Field)
		}
		return fmt.Errorf("%w: %w", errInvalidRequest, err)
	}
	// Token returns io.EOF only if nothing is left. More would miss an extra }
	// or ].
	if _, err := decoder.Token(); err != io.EOF {
		return fmt.Errorf("%w: the body must contain only one JSON object", errInvalidRequest)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, contentType string, status int, body any) {
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	// This fails only when the client is gone, so there is nobody to tell.
	_ = json.NewEncoder(w).Encode(body)
}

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

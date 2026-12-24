package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
)

const maxBodySize = 64 * 1024

var (
	errInvalidRequest       = errors.New("invalid request")
	errUnsupportedMediaType = errors.New("the body must be sent as JSON")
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
		return fmt.Errorf("%w: %w", errInvalidRequest, err)
	}
	if decoder.More() {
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

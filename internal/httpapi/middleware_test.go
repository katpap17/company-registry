package httpapi

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestIDsAreDifferent(t *testing.T) {
	handler := withRequestID(http.NotFoundHandler())
	first, second := httptest.NewRecorder(), httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/", nil))
	handler.ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/", nil))

	if first.Header().Get("X-Request-ID") == second.Header().Get("X-Request-ID") {
		t.Error("two requests got the same ID")
	}
}

func TestLogRequests(t *testing.T) {
	tests := []struct {
		name       string
		handler    http.HandlerFunc
		wantStatus int
	}{
		{"status is set", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }, http.StatusTeapot},
		{"status is not set", func(http.ResponseWriter, *http.Request) {}, http.StatusOK},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&logs, nil))
			response := httptest.NewRecorder()

			withRequestID(logRequests(logger, tt.handler)).
				ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/some/path", nil))

			var entry struct {
				RequestID string `json:"request_id"`
				Method    string `json:"method"`
				Path      string `json:"path"`
				Status    int    `json:"status"`
			}
			if err := json.Unmarshal(logs.Bytes(), &entry); err != nil {
				t.Fatalf("read the log line %q: %v", logs.String(), err)
			}
			if entry.Method != http.MethodGet || entry.Path != "/some/path" || entry.Status != tt.wantStatus {
				t.Errorf("unexpected log line: %s", logs.String())
			}
			if entry.RequestID == "" || entry.RequestID != response.Header().Get("X-Request-ID") {
				t.Errorf("logged request ID %q does not match the response header", entry.RequestID)
			}
		})
	}
}

func TestRecoverPanics(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	panics := http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("panic panic") })
	response := httptest.NewRecorder()

	logRequests(logger, recoverPanics(logger, panics)).
		ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))

	if response.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500", response.Code)
	}
	if strings.Contains(response.Body.String(), "panic panic") {
		t.Error("the response contains the reason of the panic")
	}
	if !strings.Contains(logs.String(), "panic panic") {
		t.Error("the log does not contain the reason of the panic")
	}
	if !strings.Contains(logs.String(), `"status":500`) {
		t.Error("the request was not logged with status 500")
	}
}

// Package httpapi handles the HTTP requests and responses.
package httpapi

import (
	"log/slog"
	"net/http"
	"time"
)

// Config holds what the server needs.
type Config struct {
	Addr         string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	Logger       *slog.Logger
}

// NewServer returns a server with all routes of the service. The caller starts
// and stops it.
func NewServer(cfg Config) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health)

	// Each middleware wraps the one before it, so the last one runs first.
	handler := recoverPanics(cfg.Logger, mux)
	handler = logRequests(cfg.Logger, handler)
	handler = withRequestID(handler)

	return &http.Server{
		Addr:         cfg.Addr,
		Handler:      handler,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
		ErrorLog:     slog.NewLogLogger(cfg.Logger.Handler(), slog.LevelError),
	}
}

// health says that the process is running.
func health(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

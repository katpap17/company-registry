// Package httpapi handles the HTTP requests and responses.
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/katpap17/company-registry/internal/auth"
	"github.com/katpap17/company-registry/internal/company"
)

// Config holds what the server needs.
type Config struct {
	Addr         string
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	Logger       *slog.Logger
	PingDatabase func(context.Context) error
	Companies    *company.Service
	Verifier     *auth.Verifier
}

// NewServer returns a server with all routes of the service. The caller starts
// and stops it.
func NewServer(cfg Config) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", health)
	mux.HandleFunc("GET /readyz", ready(cfg.Logger, cfg.PingDatabase))
	mux.HandleFunc("GET /v1/companies/{id}", getCompany(cfg.Logger, cfg.Companies))
	mux.Handle("POST /v1/companies", requireToken(cfg.Logger, cfg.Verifier, createCompany(cfg.Logger, cfg.Companies)))
	mux.Handle("PATCH /v1/companies/{id}", requireToken(cfg.Logger, cfg.Verifier, patchCompany(cfg.Logger, cfg.Companies)))
	mux.Handle("DELETE /v1/companies/{id}", requireToken(cfg.Logger, cfg.Verifier, deleteCompany(cfg.Logger, cfg.Companies)))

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

// ready says whether the service can reach the database.
func ready(logger *slog.Logger, pingDatabase func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := pingDatabase(r.Context()); err != nil {
			logger.Error("not ready", "request_id", requestID(r.Context()), "error", err)
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
}

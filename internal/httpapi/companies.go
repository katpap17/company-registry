package httpapi

import (
	"fmt"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/katpap17/company-registry/internal/company"
)

func createCompany(logger *slog.Logger, companies *company.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var in company.CreateInput
		if err := readJSON(w, r, &in); err != nil {
			writeError(w, r, logger, err)
			return
		}
		c, err := companies.Create(r.Context(), in)
		if err != nil {
			writeError(w, r, logger, err)
			return
		}
		logger.Info("company changed",
			"request_id", requestID(r.Context()),
			"user_id", userID(r.Context()),
			"operation", "create",
			"company_id", c.ID,
		)
		w.Header().Set("Location", "/v1/companies/"+c.ID.String())
		writeJSON(w, "application/json", http.StatusCreated, c)
	}
}

func getCompany(logger *slog.Logger, companies *company.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("id"))
		if err != nil {
			writeError(w, r, logger, fmt.Errorf("%w: the company ID is not a UUID", errInvalidRequest))
			return
		}
		c, err := companies.Get(r.Context(), id)
		if err != nil {
			writeError(w, r, logger, err)
			return
		}
		writeJSON(w, "application/json", http.StatusOK, c)
	}
}

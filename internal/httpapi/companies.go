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
		logOperation(logger, r, "create", c.ID)
		w.Header().Set("Location", "/v1/companies/"+c.ID.String())
		writeJSON(w, "application/json", http.StatusCreated, c)
	}
}

func getCompany(logger *slog.Logger, companies *company.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := companyID(r)
		if err != nil {
			writeError(w, r, logger, err)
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

func patchCompany(logger *slog.Logger, companies *company.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := companyID(r)
		if err != nil {
			writeError(w, r, logger, err)
			return
		}
		var in company.PatchInput
		if err := readJSON(w, r, &in); err != nil {
			writeError(w, r, logger, err)
			return
		}
		c, err := companies.Patch(r.Context(), id, in)
		if err != nil {
			writeError(w, r, logger, err)
			return
		}
		logOperation(logger, r, "patch", c.ID)
		writeJSON(w, "application/json", http.StatusOK, c)
	}
}

func deleteCompany(logger *slog.Logger, companies *company.Service) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := companyID(r)
		if err != nil {
			writeError(w, r, logger, err)
			return
		}
		if err := companies.Delete(r.Context(), id); err != nil {
			writeError(w, r, logger, err)
			return
		}
		logOperation(logger, r, "delete", id)
		w.WriteHeader(http.StatusNoContent)
	}
}

// companyID reads the ID from the path.
func companyID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		return uuid.UUID{}, fmt.Errorf("%w: the company ID is not a UUID", errInvalidRequest)
	}
	return id, nil
}

// logOperation records which user did what.
func logOperation(logger *slog.Logger, r *http.Request, operation string, id uuid.UUID) {
	logger.Info("company operation succeeded",
		"request_id", requestID(r.Context()),
		"user_id", userID(r.Context()),
		"operation", operation,
		"company_id", id,
	)
}

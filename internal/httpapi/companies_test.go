package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/katpap17/company-registry/internal/company"
)

// fakeStore keeps companies in memory. If err is set, every call fails.
type fakeStore struct {
	companies []company.Company
	err       error
}

func (s *fakeStore) InTx(_ context.Context, fn func(company.Tx) error) error {
	if s.err != nil {
		return s.err
	}
	return fn(s)
}

func (s *fakeStore) NameExists(_ context.Context, name string) (bool, error) {
	for _, c := range s.companies {
		if strings.EqualFold(c.Name, name) {
			return true, nil
		}
	}
	return false, nil
}

func (s *fakeStore) InsertCompany(_ context.Context, c company.Company) error {
	s.companies = append(s.companies, c)
	return nil
}

func (s *fakeStore) GetCompany(_ context.Context, id uuid.UUID) (company.Company, error) {
	for _, c := range s.companies {
		if c.ID == id {
			return c, nil
		}
	}
	return company.Company{}, company.ErrNotFound
}

const validBody = `{"name": "Acme", "employees": 25, "registered": true, "type": "NonProfit"}`

func postCompany(t *testing.T, store *fakeStore, contentType, body string) *httptest.ResponseRecorder {
	t.Helper()
	key, verifier := newTestKey(t)
	server := NewServer(Config{
		Logger:    slog.New(slog.DiscardHandler),
		Companies: company.NewService(store),
		Verifier:  verifier,
	})
	request := httptest.NewRequest(http.MethodPost, "/v1/companies", strings.NewReader(body))
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Authorization", "Bearer "+newToken(t, key, time.Now().Add(time.Hour)))
	response := httptest.NewRecorder()
	server.Handler.ServeHTTP(response, request)
	return response
}

func TestCreateCompany(t *testing.T) {
	store := &fakeStore{}
	response := postCompany(t, store, "application/json; charset=utf-8", validBody)

	if response.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201: %s", response.Code, response.Body)
	}
	if len(store.companies) != 1 {
		t.Fatalf("%d companies were saved, want 1", len(store.companies))
	}
	saved := store.companies[0]
	if got, want := response.Header().Get("Location"), "/v1/companies/"+saved.ID.String(); got != want {
		t.Errorf("Location = %q, want %q", got, want)
	}
	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", got)
	}
	var got company.Company
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got != saved {
		t.Errorf("response = %+v, want the saved company %+v", got, saved)
	}
	if !strings.Contains(response.Body.String(), `"description":null`) {
		t.Errorf("the response has no empty description: %s", response.Body)
	}
}

func TestCreateCompanyErrors(t *testing.T) {
	const jsonType = "application/json"
	tests := []struct {
		name        string
		contentType string
		body        string
		wantStatus  int
		wantCode    string
		wantText    string // must appear in the response
	}{
		{"broken JSON", jsonType, `{"name":`, 400, "invalid_request", ""},
		{"two objects", jsonType, validBody + validBody, 400, "invalid_request", "only one"},
		{"unknown field", jsonType, `{"id": "1"}`, 400, "invalid_request", "id"},
		{"text as a number", jsonType, strings.Replace(validBody, "25", `"many"`, 1), 400, "invalid_request", "employees"},
		{"number is too large", jsonType, strings.Replace(validBody, "25", "2147483648", 1), 400, "invalid_request", "employees"},
		{"broken rule", jsonType, strings.Replace(validBody, "25", "-1", 1), 400, "validation_failed", `"field":"employees"`},
		{"name is taken", jsonType, strings.Replace(validBody, "Acme", "TAKEN", 1), 409, "name_taken", ""},
		{"body is too large", jsonType, `{"name": "` + strings.Repeat("a", maxBodySize) + `"}`, 413, "body_too_large", ""},
		{"not sent as JSON", "text/plain", validBody, 415, "unsupported_media_type", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &fakeStore{companies: []company.Company{{Name: "Taken"}}}
			response := postCompany(t, store, tt.contentType, tt.body)

			checkProblem(t, response, tt.wantStatus, tt.wantCode)
			if !strings.Contains(response.Body.String(), tt.wantText) {
				t.Errorf("the response does not mention %q: %s", tt.wantText, response.Body)
			}
			if len(store.companies) != 1 {
				t.Error("the company was saved")
			}
		})
	}
}

func TestUnexpectedErrorShowsNoDetails(t *testing.T) {
	response := postCompany(t, &fakeStore{err: errors.New("panic panic")}, "application/json", validBody)

	checkProblem(t, response, 500, "internal_error")
	if strings.Contains(response.Body.String(), "panic panic") {
		t.Errorf("the response contains the details: %s", response.Body)
	}
}

func TestGetCompany(t *testing.T) {
	saved := company.Company{ID: uuid.New(), Name: "Acme", Type: company.NonProfit}
	server := NewServer(Config{
		Logger:    slog.New(slog.DiscardHandler),
		Companies: company.NewService(&fakeStore{companies: []company.Company{saved}}),
	})
	// None of these requests has a token, because get is public.
	get := func(id string) *httptest.ResponseRecorder {
		response := httptest.NewRecorder()
		server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/v1/companies/"+id, nil))
		return response
	}

	response := get(saved.ID.String())
	var got company.Company
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if response.Code != http.StatusOK || got != saved {
		t.Errorf("got status %d and %+v, want 200 and %+v", response.Code, got, saved)
	}

	checkProblem(t, get(uuid.New().String()), 404, "company_not_found")
	checkProblem(t, get("123"), 400, "invalid_request")
}

func checkProblem(t *testing.T, response *httptest.ResponseRecorder, wantStatus int, wantCode string) {
	t.Helper()
	var got problem
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatalf("read the response %q: %v", response.Body, err)
	}
	if response.Code != wantStatus || got.Status != wantStatus || got.Code != wantCode || got.Title == "" {
		t.Errorf("got status %d and body %s, want %d and %s", response.Code, response.Body, wantStatus, wantCode)
	}
	if contentType := response.Header().Get("Content-Type"); contentType != "application/problem+json" {
		t.Errorf("Content-Type = %q, want application/problem+json", contentType)
	}
}

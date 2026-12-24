package httpapi

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/katpap17/company-registry/internal/auth"
	"github.com/katpap17/company-registry/internal/company"
)

// testKey is shared by all tests, because creating a key is slow.
var testKey = sync.OnceValues(func() (*rsa.PrivateKey, error) {
	return rsa.GenerateKey(rand.Reader, 2048)
})

// newTestKey returns a private key, and a verifier that accepts its tokens.
func newTestKey(t *testing.T) (*rsa.PrivateKey, *auth.Verifier) {
	t.Helper()
	key, err := testKey()
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	publicPEM := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
	verifier, err := auth.NewVerifier(publicPEM, "test-issuer", "test-audience")
	if err != nil {
		t.Fatal(err)
	}
	return key, verifier
}

func newToken(t *testing.T, key *rsa.PrivateKey, expires time.Time) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.RegisteredClaims{
		Issuer:    "test-issuer",
		Audience:  jwt.ClaimStrings{"test-audience"},
		Subject:   "user-1",
		ExpiresAt: jwt.NewNumericDate(expires),
	}).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestCreateCompanyNeedsAToken(t *testing.T) {
	key, verifier := newTestKey(t)
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	inAnHour := time.Now().Add(time.Hour)
	valid := newToken(t, key, inAnHour)

	tests := []struct {
		name          string
		authorization string
		wantStatus    int
	}{
		{"valid token", "Bearer " + valid, http.StatusCreated},
		{"no header", "", http.StatusUnauthorized},
		{"no token", "Bearer ", http.StatusUnauthorized},
		{"not a bearer token", "Basic " + valid, http.StatusUnauthorized},
		{"signed with a different key", "Bearer " + newToken(t, otherKey, inAnHour), http.StatusUnauthorized},
		{"expired", "Bearer " + newToken(t, key, time.Now().Add(-time.Hour)), http.StatusUnauthorized},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			store := &fakeStore{}
			server := NewServer(Config{
				Logger:    slog.New(slog.NewJSONHandler(&logs, nil)),
				Companies: company.NewService(store),
				Verifier:  verifier,
			})
			request := httptest.NewRequest(http.MethodPost, "/v1/companies", strings.NewReader(validBody))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("Authorization", tt.authorization)
			response := httptest.NewRecorder()
			server.Handler.ServeHTTP(response, request)

			// A valid token always starts with this, whoever signed it.
			if strings.Contains(logs.String(), "eyJ") {
				t.Errorf("the log contains the token: %s", &logs)
			}
			if tt.wantStatus == http.StatusCreated {
				if response.Code != http.StatusCreated {
					t.Errorf("status = %d, want 201: %s", response.Code, response.Body)
				}
				if !strings.Contains(logs.String(), `"user_id":"user-1","operation":"create","company_id":"`+store.companies[0].ID.String()) {
					t.Errorf("the log does not say who created the company: %s", &logs)
				}
				return
			}
			checkProblem(t, response, tt.wantStatus, "unauthorized")
			if got := response.Header().Get("WWW-Authenticate"); got != "Bearer" {
				t.Errorf("WWW-Authenticate = %q, want Bearer", got)
			}
			if len(store.companies) != 0 {
				t.Error("the company was saved")
			}
		})
	}
}

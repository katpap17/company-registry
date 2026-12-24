package auth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	testIssuer   = "test-issuer"
	testAudience = "test-audience"
)

func newKey(t *testing.T) (private *rsa.PrivateKey, publicPEM []byte) {
	t.Helper()
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(&private.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return private, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})
}

func TestVerify(t *testing.T) {
	key, publicPEM := newKey(t)
	otherKey, _ := newKey(t)
	verifier, err := NewVerifier(publicPEM, testIssuer, testAudience)
	if err != nil {
		t.Fatal(err)
	}

	unchanged := func(*jwt.RegisteredClaims) {}
	tests := []struct {
		name   string
		method jwt.SigningMethod
		key    any
		change func(*jwt.RegisteredClaims)
		valid  bool
	}{
		{"valid", jwt.SigningMethodRS256, key, unchanged, true},
		{"wrong key", jwt.SigningMethodRS256, otherKey, unchanged, false},
		{"expired", jwt.SigningMethodRS256, key, func(c *jwt.RegisteredClaims) {
			c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))
		}, false},
		{"no expiry time", jwt.SigningMethodRS256, key, func(c *jwt.RegisteredClaims) { c.ExpiresAt = nil }, false},
		{"wrong issuer", jwt.SigningMethodRS256, key, func(c *jwt.RegisteredClaims) { c.Issuer = "other" }, false},
		{"no issuer", jwt.SigningMethodRS256, key, func(c *jwt.RegisteredClaims) { c.Issuer = "" }, false},
		{"wrong audience", jwt.SigningMethodRS256, key, func(c *jwt.RegisteredClaims) { c.Audience = jwt.ClaimStrings{"other"} }, false},
		{"no audience", jwt.SigningMethodRS256, key, func(c *jwt.RegisteredClaims) { c.Audience = nil }, false},
		{"no user ID", jwt.SigningMethodRS256, key, func(c *jwt.RegisteredClaims) { c.Subject = "" }, false},
		{"wrong algorithm", jwt.SigningMethodRS512, key, unchanged, false},
		{"signed with the public key", jwt.SigningMethodHS256, publicPEM, unchanged, false},
		{"not signed", jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, unchanged, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := jwt.RegisteredClaims{
				Issuer:    testIssuer,
				Audience:  jwt.ClaimStrings{testAudience},
				Subject:   "user-1",
				ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
			}
			tt.change(&claims)
			token, err := jwt.NewWithClaims(tt.method, claims).SignedString(tt.key)
			if err != nil {
				t.Fatal(err)
			}

			userID, err := verifier.Verify(token)

			if tt.valid && (err != nil || userID != "user-1") {
				t.Errorf("got user %q and error %v, want user-1 and no error", userID, err)
			}
			if !tt.valid && (err == nil || userID != "") {
				t.Errorf("got user %q and error %v, want no user and an error", userID, err)
			}
		})
	}
}

func TestVerifyRejectsTextThatIsNotAToken(t *testing.T) {
	_, publicPEM := newKey(t)
	verifier, err := NewVerifier(publicPEM, testIssuer, testAudience)
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{"", "hello", "a.b.c"} {
		if _, err := verifier.Verify(token); err == nil {
			t.Errorf("%q was accepted", token)
		}
	}
}

func TestNewVerifierRejectsBadSettings(t *testing.T) {
	_, publicPEM := newKey(t)
	tests := []struct {
		name             string
		key              []byte
		issuer, audience string
	}{
		{"bad key", []byte("not a key"), testIssuer, testAudience},
		{"no issuer", publicPEM, "", testAudience},
		{"no audience", publicPEM, testIssuer, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := NewVerifier(tt.key, tt.issuer, tt.audience); err == nil {
				t.Error("expected an error")
			}
		})
	}
}

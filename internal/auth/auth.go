// Package auth checks the tokens that clients send.
package auth

import (
	"crypto/rsa"
	"errors"
	"fmt"

	"github.com/golang-jwt/jwt/v5"
)

// Verifier checks JWTs that are signed with RS256.
type Verifier struct {
	publicKey *rsa.PublicKey
	parser    *jwt.Parser
}

// NewVerifier returns a Verifier that accepts only tokens signed by the owner
// of the public key, from this issuer and for this audience.
func NewVerifier(publicKeyPEM []byte, issuer, audience string) (*Verifier, error) {
	// The JWT library skips the check of an empty issuer or audience.
	if issuer == "" || audience == "" {
		return nil, errors.New("the token issuer and audience must not be empty")
	}
	publicKey, err := jwt.ParseRSAPublicKeyFromPEM(publicKeyPEM)
	if err != nil {
		return nil, fmt.Errorf("read the public key: %w", err)
	}

	parser := jwt.NewParser(
		jwt.WithValidMethods([]string{jwt.SigningMethodRS256.Alg()}),
		jwt.WithIssuer(issuer),
		jwt.WithAudience(audience),
		jwt.WithExpirationRequired(),
	)
	return &Verifier{publicKey: publicKey, parser: parser}, nil
}

// Verify returns the user ID from a valid token
func (v *Verifier) Verify(token string) (userID string, err error) {
	var claims jwt.RegisteredClaims
	_, err = v.parser.ParseWithClaims(token, &claims, func(*jwt.Token) (any, error) {
		return v.publicKey, nil
	})
	if err != nil {
		return "", fmt.Errorf("verify the token: %w", err)
	}
	if claims.Subject == "" {
		return "", errors.New("verify the token: it has no user ID")
	}
	return claims.Subject, nil
}

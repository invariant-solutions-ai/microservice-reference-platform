// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

// Package fake provides test implementations of authentication interfaces.
package fake

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth"
)

type TokenProvider struct {
	clientID string
	subject  string
	scopes   []string
	key      *rsa.PrivateKey
	keyID    string
	now      func() time.Time
}

var _ auth.TokenProvider = (*TokenProvider)(nil)

func NewTokenProvider(clientID string, scopes []string) (*TokenProvider, error) {
	if strings.TrimSpace(clientID) == "" {
		return nil, errors.New("fake client ID is required")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate local signing key: %w", err)
	}
	return NewTokenProviderWithKey(clientID, scopes, key)
}

func NewTokenProviderWithKey(clientID string, scopes []string, key *rsa.PrivateKey) (*TokenProvider, error) {
	clientID = strings.TrimSpace(clientID)
	if clientID == "" {
		return nil, errors.New("fake client ID is required")
	}
	if key == nil {
		return nil, errors.New("fake signing key is required")
	}
	if err := key.Validate(); err != nil {
		return nil, fmt.Errorf("invalid fake signing key: %w", err)
	}
	fingerprint := sha256.Sum256(x509.MarshalPKCS1PublicKey(&key.PublicKey))
	return &TokenProvider{
		clientID: clientID,
		subject:  clientID,
		scopes:   strings.Fields(strings.Join(scopes, " ")),
		key:      key,
		keyID:    base64.RawURLEncoding.EncodeToString(fingerprint[:]),
		now:      time.Now,
	}, nil
}

// ForSubject returns a copy of the provider that mints tokens for subject
// instead of the client itself.
func (p *TokenProvider) ForSubject(subject string) (*TokenProvider, error) {
	subject = strings.TrimSpace(subject)
	if subject == "" {
		return nil, errors.New("fake subject is required")
	}
	copied := *p
	copied.subject = subject
	return &copied, nil
}

func (p *TokenProvider) GetToken(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	now := p.now()
	claims := jwt.MapClaims{
		"iss": Issuer, "sub": p.subject, "client_id": p.clientID,
		"token_use": "access", "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}
	if len(p.scopes) != 0 {
		claims["scope"] = strings.Join(p.scopes, " ")
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
	token.Header["kid"] = p.keyID
	signed, err := token.SignedString(p.key)
	if err != nil {
		return "", fmt.Errorf("sign local client token: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return signed, nil
}

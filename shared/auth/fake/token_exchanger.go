// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package fake

import (
	"context"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth"
)

const (
	Issuer   = "local-edge"
	ClientID = "local-edge"
	Audience = "orders"
)

type TokenExchanger struct {
	actor auth.TokenProvider
	key   *rsa.PrivateKey
	keyID string
}

var _ auth.TokenExchanger = (*TokenExchanger)(nil)

func NewTokenExchanger() (*TokenExchanger, error) {
	provider, err := NewTokenProvider(ClientID, []string{"orders/act"})
	if err != nil {
		return nil, err
	}
	return &TokenExchanger{actor: provider, key: provider.key, keyID: provider.keyID}, nil
}

func (e *TokenExchanger) ServeJWKS(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]string{
		"kty": "RSA", "kid": e.keyID, "use": "sig", "alg": "RS256",
		"n": base64.RawURLEncoding.EncodeToString(e.key.N.Bytes()),
		"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(e.key.E)).Bytes()),
	}}})
}

func (e *TokenExchanger) Exchange(ctx context.Context, request auth.TokenExchangeRequest) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if strings.TrimSpace(request.SubjectToken) == "" {
		return "", errors.New("subject token is required")
	}

	// The caller must authenticate the subject token before invoking Exchange.
	claims := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(request.SubjectToken, claims); err != nil {
		return "", fmt.Errorf("parse subject token: %w", err)
	}
	subject, err := claims.GetSubject()
	if err != nil || strings.TrimSpace(subject) == "" {
		return "", errors.New("subject token must have a subject")
	}
	if err := jwt.NewValidator(jwt.WithExpirationRequired()).Validate(claims); err != nil {
		return "", fmt.Errorf("invalid subject token claims: %w", err)
	}

	actorToken, err := e.actor.GetToken(ctx)
	if err != nil {
		return "", fmt.Errorf("acquire local actor token: %w", err)
	}
	actorClaims := jwt.MapClaims{}
	_, err = jwt.ParseWithClaims(actorToken, actorClaims, func(*jwt.Token) (any, error) {
		return &e.key.PublicKey, nil
	}, jwt.WithValidMethods([]string{"RS256"}))
	if err != nil {
		return "", fmt.Errorf("parse local actor token: %w", err)
	}
	actorSubject, err := actorClaims.GetSubject()
	if err != nil || actorSubject == "" {
		return "", errors.New("local actor token must have a subject")
	}

	delegated := jwt.MapClaims{
		"iss":       Issuer,
		"sub":       subject,
		"aud":       Audience,
		"iat":       time.Now().Unix(),
		"exp":       claims["exp"],
		"act":       map[string]string{"sub": actorSubject},
		"client_id": ClientID,
		"token_use": "access",
	}
	if scope, ok := claims["scope"].(string); ok {
		delegated["scope"] = scope
	}
	token := jwt.NewWithClaims(jwt.SigningMethodRS256, delegated)
	token.Header["kid"] = e.keyID
	return token.SignedString(e.key)
}

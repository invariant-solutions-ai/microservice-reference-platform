// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package cognito

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/auth"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/identity"
)

var (
	ErrIssuerRequired       = errors.New("Cognito issuer is required")
	ErrClientIDRequired     = errors.New("Cognito client ID is required")
	ErrKeyProviderRequired  = errors.New("Cognito key provider is required")
	ErrTokenRequired        = errors.New("access token is required")
	ErrTokenParse           = errors.New("parse Cognito access token")
	ErrInvalidSigningMethod = errors.New("Cognito access token must use RS256")
	ErrTokenSignature       = errors.New("verify Cognito access token")
	ErrTokenClaims          = errors.New("validate Cognito access token")
	ErrSubjectMissing       = errors.New("Cognito access token has no subject")
	ErrInvalidTokenUse      = errors.New("Cognito token is not an access token")
	ErrInvalidClient        = errors.New("Cognito access token has unexpected client ID")
)

type KeyProvider interface {
	VerifySignature(context.Context, string) ([]byte, error)
}

type Authenticator struct {
	issuer   string
	clientID string
	keys     KeyProvider
}

type accessTokenClaims struct {
	jwt.RegisteredClaims
	TokenUse string `json:"token_use"`
	ClientID string `json:"client_id"`
	Scope    string `json:"scope"`
}

var _ auth.Authenticator = (*Authenticator)(nil)

func NewAuthenticator(issuer, clientID string, keys KeyProvider) (*Authenticator, error) {
	issuer = strings.TrimSpace(issuer)
	clientID = strings.TrimSpace(clientID)
	if issuer == "" {
		return nil, ErrIssuerRequired
	}
	if clientID == "" {
		return nil, ErrClientIDRequired
	}
	if keys == nil {
		return nil, ErrKeyProviderRequired
	}
	return &Authenticator{issuer: issuer, clientID: clientID, keys: keys}, nil
}

func (a *Authenticator) Authenticate(ctx context.Context, rawToken string) (*identity.Identity, error) {
	rawToken = strings.TrimSpace(rawToken)
	if rawToken == "" {
		return nil, ErrTokenRequired
	}
	claims := &accessTokenClaims{}
	token, _, err := jwt.NewParser().ParseUnverified(rawToken, claims)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTokenParse, err)
	}
	if token.Method.Alg() != "RS256" {
		return nil, ErrInvalidSigningMethod
	}
	if _, err := a.keys.VerifySignature(ctx, rawToken); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTokenSignature, err)
	}
	if err := jwt.NewValidator(jwt.WithIssuer(a.issuer), jwt.WithExpirationRequired()).Validate(claims); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrTokenClaims, err)
	}
	if claims.TokenUse != "access" {
		return nil, ErrInvalidTokenUse
	}
	if claims.ClientID != a.clientID {
		return nil, ErrInvalidClient
	}
	subject := strings.TrimSpace(claims.Subject)
	if subject == "" {
		return nil, ErrSubjectMissing
	}
	return &identity.Identity{Subject: subject, Scopes: strings.Fields(claims.Scope)}, nil
}

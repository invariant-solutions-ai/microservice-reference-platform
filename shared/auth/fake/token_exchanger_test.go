// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package fake

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth/cognito"
)

func subjectToken(t *testing.T, claims jwt.MapClaims) string {
	t.Helper()
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte("subject-signing-key"))
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestTokenExchangerDerivesSignedToken(t *testing.T) {
	exchanger, err := NewTokenExchanger()
	if err != nil {
		t.Fatal(err)
	}
	expiry := time.Now().Add(time.Hour).Unix()
	subject := subjectToken(t, jwt.MapClaims{
		"sub": "user-123", "scope": "orders/read orders/write", "exp": expiry,
	})
	token, err := exchanger.Exchange(t.Context(), auth.TokenExchangeRequest{SubjectToken: subject})
	if err != nil {
		t.Fatal(err)
	}
	if token == subject {
		t.Fatal("Exchange() returned the incoming token unchanged")
	}
	claims := jwt.MapClaims{}
	_, err = jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) {
		return &exchanger.key.PublicKey, nil
	}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithAudience("orders"))
	if err != nil {
		t.Fatalf("verify delegated token: %v", err)
	}
	if claims["sub"] != "user-123" || claims["scope"] != "orders/read orders/write" || claims["iss"] != "local-edge" || int64(claims["exp"].(float64)) != expiry {
		t.Fatalf("unexpected delegated claims: %v", claims)
	}
	actor, ok := claims["act"].(map[string]any)
	if !ok || actor["sub"] != "local-edge" {
		t.Fatalf("unexpected actor claim: %v", claims["act"])
	}

	other, err := NewTokenExchanger()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := jwt.Parse(token, func(*jwt.Token) (any, error) { return &other.key.PublicKey, nil }); err == nil {
		t.Fatal("token verified with another exchanger's key")
	}
}

func TestTokenExchangerRejectsInvalidSubject(t *testing.T) {
	exchanger, err := NewTokenExchanger()
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{
		"  ",
		"not-a-jwt",
		subjectToken(t, jwt.MapClaims{"sub": "user"}),
		subjectToken(t, jwt.MapClaims{"exp": time.Now().Add(time.Hour).Unix()}),
		subjectToken(t, jwt.MapClaims{"sub": "user", "exp": time.Now().Add(-time.Hour).Unix()}),
	} {
		if _, err := exchanger.Exchange(t.Context(), auth.TokenExchangeRequest{SubjectToken: token}); err == nil {
			t.Fatal("Exchange() accepted an invalid subject token")
		}
	}
}

func TestTokenExchangerRespectsCancellation(t *testing.T) {
	exchanger, err := NewTokenExchanger()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := exchanger.Exchange(ctx, auth.TokenExchangeRequest{SubjectToken: "user-token"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Exchange() error = %v, want context cancellation", err)
	}
}

func TestJWKSRefreshAfterSigningKeyRotation(t *testing.T) {
	first, err := NewTokenExchanger()
	if err != nil {
		t.Fatal(err)
	}
	var current atomic.Pointer[TokenExchanger]
	current.Store(first)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		current.Load().ServeJWKS(w, r)
	}))
	defer server.Close()
	authenticator, err := cognito.NewDelegatedAuthenticator(Issuer, ClientID, Audience, oidc.NewRemoteKeySet(t.Context(), server.URL))
	if err != nil {
		t.Fatal(err)
	}
	subject := subjectToken(t, jwt.MapClaims{"sub": "user", "scope": "orders/read", "exp": time.Now().Add(time.Hour).Unix()})
	for i := 0; i < 2; i++ {
		if i == 1 {
			next, err := NewTokenExchanger()
			if err != nil {
				t.Fatal(err)
			}
			current.Store(next)
		}
		token, err := current.Load().Exchange(t.Context(), auth.TokenExchangeRequest{SubjectToken: subject})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := authenticator.Authenticate(t.Context(), token); err != nil {
			t.Fatalf("authenticate after rotation %d: %v", i, err)
		}
	}
}

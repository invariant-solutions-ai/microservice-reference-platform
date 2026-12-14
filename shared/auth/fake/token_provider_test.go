// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package fake

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestTokenProviderMintsClientToken(t *testing.T) {
	scopes := []string{"orders/act"}
	provider, err := NewTokenProvider(" client-id ", scopes)
	if err != nil {
		t.Fatal(err)
	}
	scopes[0] = "changed"
	now := time.Now().Truncate(time.Second)
	provider.now = func() time.Time { return now }

	first, err := provider.GetToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	claims := jwt.MapClaims{}
	parsed, err := jwt.ParseWithClaims(first, claims, func(*jwt.Token) (any, error) {
		return &provider.key.PublicKey, nil
	}, jwt.WithValidMethods([]string{"RS256"}), jwt.WithIssuer(Issuer), jwt.WithExpirationRequired())
	if err != nil {
		t.Fatalf("verify client token: %v", err)
	}
	if parsed.Header["kid"] != provider.keyID || claims["sub"] != "client-id" || claims["client_id"] != "client-id" ||
		claims["token_use"] != "access" || claims["scope"] != "orders/act" ||
		int64(claims["iat"].(float64)) != now.Unix() || int64(claims["exp"].(float64)) != now.Add(time.Hour).Unix() {
		t.Fatalf("unexpected client token claims: %v", claims)
	}

	provider.now = func() time.Time { return now.Add(time.Hour) }
	second, err := provider.GetToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatal("GetToken() did not mint a fresh token")
	}
	secondClaims := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(second, secondClaims); err != nil {
		t.Fatal(err)
	}
	if int64(secondClaims["exp"].(float64)) != now.Add(2*time.Hour).Unix() {
		t.Fatal("fresh token did not receive a new expiration")
	}
}

func TestTokenProviderRejectsEmptyClientID(t *testing.T) {
	if _, err := NewTokenProvider("  ", nil); err == nil {
		t.Fatal("NewTokenProvider() accepted an empty client ID")
	}
}

func TestTokenProviderRespectsCancellation(t *testing.T) {
	provider, err := NewTokenProvider("client-id", nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := provider.GetToken(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("GetToken() error = %v, want context cancellation", err)
	}
}

func TestTokenProviderForSubject(t *testing.T) {
	provider, err := NewTokenProvider("client-id", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.ForSubject(" "); err == nil {
		t.Fatal("ForSubject() accepted an empty subject")
	}
	user, err := provider.ForSubject("user-b")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		provider *TokenProvider
		want     string
	}{{user, "user-b"}, {provider, "client-id"}} {
		token, err := tt.provider.GetToken(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		claims := jwt.MapClaims{}
		if _, _, err := jwt.NewParser().ParseUnverified(token, claims); err != nil {
			t.Fatal(err)
		}
		if claims["sub"] != tt.want || claims["client_id"] != "client-id" {
			t.Fatalf("claims = %v, want subject %q", claims, tt.want)
		}
	}
}

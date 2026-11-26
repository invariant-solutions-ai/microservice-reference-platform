// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package cognito

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
)

func TestAuthenticateCognitoAccessToken(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "kid": "test-key", "alg": "RS256", "use": "sig",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	defer jwks.Close()
	const issuer = "https://issuer.example.com/pool"
	authenticator, err := NewAuthenticator(issuer, "client-id", oidc.NewRemoteKeySet(context.Background(), jwks.URL))
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name         string
		mutate       func(jwt.MapClaims)
		badSignature bool
		wantErr      error
	}{
		{name: "valid"},
		{name: "wrong issuer", mutate: func(c jwt.MapClaims) { c["iss"] = "https://wrong.example" }, wantErr: jwt.ErrTokenInvalidIssuer},
		{name: "wrong client", mutate: func(c jwt.MapClaims) { c["client_id"] = "other" }, wantErr: ErrInvalidClient},
		{name: "id token", mutate: func(c jwt.MapClaims) { c["token_use"] = "id" }, wantErr: ErrInvalidTokenUse},
		{name: "expired", mutate: func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() }, wantErr: jwt.ErrTokenExpired},
		{name: "missing expiry", mutate: func(c jwt.MapClaims) { delete(c, "exp") }, wantErr: jwt.ErrTokenRequiredClaimMissing},
		{name: "missing subject", mutate: func(c jwt.MapClaims) { delete(c, "sub") }, wantErr: ErrSubjectMissing},
		{name: "invalid signature", badSignature: true, wantErr: ErrTokenSignature},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			claims := jwt.MapClaims{"iss": issuer, "sub": "user-123", "client_id": "client-id", "token_use": "access", "scope": "orders/read orders/write", "exp": time.Now().Add(time.Hour).Unix()}
			if tt.mutate != nil {
				tt.mutate(claims)
			}
			signingKey := key
			if tt.badSignature {
				signingKey, err = rsa.GenerateKey(rand.Reader, 2048)
				if err != nil {
					t.Fatal(err)
				}
			}
			token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
			token.Header["kid"] = "test-key"
			raw, err := token.SignedString(signingKey)
			if err != nil {
				t.Fatal(err)
			}
			got, err := authenticator.Authenticate(t.Context(), raw)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Authenticate() error = %v, want %v", err, tt.wantErr)
				}
				if (errors.Is(tt.wantErr, jwt.ErrTokenInvalidIssuer) ||
					errors.Is(tt.wantErr, jwt.ErrTokenExpired) ||
					errors.Is(tt.wantErr, jwt.ErrTokenRequiredClaimMissing)) &&
					!errors.Is(err, ErrTokenClaims) {
					t.Fatalf("Authenticate() error = %v, want %v", err, ErrTokenClaims)
				}
				return
			}

			if err != nil || got == nil || got.Subject != "user-123" || len(got.Scopes) != 2 {
				t.Fatalf("Authenticate() = %#v, %v", got, err)
			}
		})
	}
}

type failingKeyProvider struct{ err error }

func (k failingKeyProvider) VerifySignature(context.Context, string) ([]byte, error) {
	return nil, k.err
}

func TestAuthenticatorErrorTypes(t *testing.T) {
	keyError := errors.New("key provider failed")
	keys := failingKeyProvider{err: keyError}
	for _, tt := range []struct {
		name, issuer, clientID string
		keys                   KeyProvider
		wantErr                error
	}{
		{name: "missing issuer", clientID: "client", keys: keys, wantErr: ErrIssuerRequired},
		{name: "missing client", issuer: "issuer", keys: keys, wantErr: ErrClientIDRequired},
		{name: "missing keys", issuer: "issuer", clientID: "client", wantErr: ErrKeyProviderRequired},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewAuthenticator(tt.issuer, tt.clientID, tt.keys)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewAuthenticator() error = %v, want %v", err, tt.wantErr)
			}

		})
	}

	authenticator, err := NewAuthenticator("issuer", "client", keys)
	if err != nil {
		t.Fatal(err)
	}
	_, err = authenticator.Authenticate(t.Context(), "")
	if !errors.Is(err, ErrTokenRequired) {
		t.Fatalf("empty token error = %v", err)
	}
	_, err = authenticator.Authenticate(t.Context(), "not-a-token")
	if !errors.Is(err, ErrTokenParse) || !errors.Is(err, jwt.ErrTokenMalformed) {
		t.Fatalf("malformed token error = %v", err)
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{})
	raw, err := token.SignedString([]byte("test-secret"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = authenticator.Authenticate(t.Context(), raw)
	if !errors.Is(err, ErrInvalidSigningMethod) {
		t.Fatalf("wrong algorithm error = %v", err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	token = jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{})
	raw, err = token.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	_, err = authenticator.Authenticate(t.Context(), raw)
	if !errors.Is(err, ErrTokenSignature) || !errors.Is(err, keyError) {
		t.Fatalf("signature error = %v", err)
	}
}

func TestDelegatedAuthenticatorRequiresAudience(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	jwks := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "kid": "test-key", "alg": "RS256", "use": "sig",
			"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
			"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
		}}})
	}))
	defer jwks.Close()
	keys := oidc.NewRemoteKeySet(context.Background(), jwks.URL)
	if _, err := NewDelegatedAuthenticator("issuer", "client", "", keys); err == nil {
		t.Fatal("empty audience accepted")
	}
	authenticator, err := NewDelegatedAuthenticator("issuer", "client", "orders", keys)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, audience string
		wantErr        bool
	}{
		{"correct audience", "orders", false},
		{"wrong audience", "another-service", true},
		{"missing audience", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := jwt.MapClaims{"iss": "issuer", "sub": "user", "client_id": "client", "token_use": "access", "exp": time.Now().Add(time.Hour).Unix()}
			if tc.audience != "" {
				claims["aud"] = tc.audience
			}
			token := jwt.NewWithClaims(jwt.SigningMethodRS256, claims)
			token.Header["kid"] = "test-key"
			raw, err := token.SignedString(key)
			if err != nil {
				t.Fatal(err)
			}
			_, err = authenticator.Authenticate(t.Context(), raw)
			if tc.wantErr && !errors.Is(err, jwt.ErrTokenInvalidAudience) && !errors.Is(err, jwt.ErrTokenRequiredClaimMissing) {
				t.Fatalf("Authenticate() error = %v, want audience error", err)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("Authenticate() error = %v", err)
			}
		})
	}
}

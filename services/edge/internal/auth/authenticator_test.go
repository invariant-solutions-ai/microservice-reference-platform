// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNewAuthenticatorDiscoversConfiguredIssuer(t *testing.T) {
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/openid-configuration" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"issuer": "` + providerURL(r) + `",
			"authorization_endpoint": "` + providerURL(r) + `/authorize",
			"token_endpoint": "` + providerURL(r) + `/token",
			"jwks_uri": "` + providerURL(r) + `/keys"
		}`))
	}))
	defer provider.Close()

	authenticator, err := NewAuthenticator(t.Context(), provider.URL, "microservice-reference-platform", "")
	if err != nil {
		t.Fatalf("NewAuthenticator() error = %v", err)
	}
	if authenticator == nil {
		t.Fatal("NewAuthenticator() = nil, want authenticator")
	}
}

func TestNewAuthenticatorRejectsIssuerDiscoveryFailure(t *testing.T) {
	provider := httptest.NewServer(http.NotFoundHandler())
	provider.Close()

	authenticator, err := NewAuthenticator(t.Context(), provider.URL, "microservice-reference-platform", "")
	if err == nil {
		t.Fatal("NewAuthenticator() error = nil, want discovery error")
	}
	if authenticator != nil {
		t.Fatal("NewAuthenticator() authenticator != nil on discovery failure")
	}
}

func providerURL(r *http.Request) string {
	return "http://" + r.Host
}

func TestAuthenticateValidatesTokenAndExpectedAudience(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"issuer":                                providerURL(r),
				"jwks_uri":                              providerURL(r) + "/keys",
				"id_token_signing_alg_values_supported": []string{"RS256"},
			})
		case "/keys":
			_ = json.NewEncoder(w).Encode(map[string]any{"keys": []any{map[string]any{
				"kty": "RSA", "kid": "test-key", "alg": "RS256", "use": "sig",
				"n": base64.RawURLEncoding.EncodeToString(key.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(key.E)).Bytes()),
			}}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer provider.Close()

	const clientID = "edge-client"
	const expectedAudience = "orders-api"
	authenticator, err := NewAuthenticator(t.Context(), provider.URL, clientID, expectedAudience)
	if err != nil {
		t.Fatalf("NewAuthenticator() error = %v", err)
	}
	withoutExpectedAudience, err := NewAuthenticator(t.Context(), provider.URL, clientID, "")
	if err != nil {
		t.Fatalf("NewAuthenticator() error = %v", err)
	}

	tests := []struct {
		name        string
		audiences   []string
		issuer      string
		expiry      time.Time
		auth        *Authenticator
		wantSuccess bool
	}{
		{"valid", []string{clientID, expectedAudience}, provider.URL, time.Now().Add(time.Hour), authenticator, true},
		{"missing expected audience", []string{clientID}, provider.URL, time.Now().Add(time.Hour), authenticator, false},
		{"missing client audience", []string{expectedAudience}, provider.URL, time.Now().Add(time.Hour), authenticator, false},
		{"optional expected audience", []string{clientID}, provider.URL, time.Now().Add(time.Hour), withoutExpectedAudience, true},
		{"wrong issuer", []string{clientID, expectedAudience}, "https://wrong.example", time.Now().Add(time.Hour), authenticator, false},
		{"expired", []string{clientID, expectedAudience}, provider.URL, time.Now().Add(-time.Hour), authenticator, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			token := signTestToken(t, key, map[string]any{
				"iss": tt.issuer, "sub": "test-subject", "aud": tt.audiences,
				"iat": time.Now().Add(-time.Minute).Unix(), "exp": tt.expiry.Unix(),
			})
			identity, err := tt.auth.Authenticate(t.Context(), token)
			if !tt.wantSuccess {
				if err == nil {
					t.Fatal("Authenticate() error = nil, want rejection")
				}
				return
			}
			if err != nil {
				t.Fatalf("Authenticate() error = %v", err)
			}
			if identity == nil || identity.Subject != "test-subject" {
				t.Fatalf("Authenticate() identity = %#v, want test-subject", identity)
			}
		})
	}

	t.Run("invalid signature", func(t *testing.T) {
		token := signTestToken(t, key, map[string]any{
			"iss": provider.URL, "sub": "test-subject", "aud": []string{clientID, expectedAudience},
			"iat": time.Now().Add(-time.Minute).Unix(), "exp": time.Now().Add(time.Hour).Unix(),
		})
		parts := strings.Split(token, ".")
		parts[2] = base64.RawURLEncoding.EncodeToString(make([]byte, key.Size()))
		if _, err := authenticator.Authenticate(t.Context(), strings.Join(parts, ".")); err == nil {
			t.Fatal("Authenticate() error = nil, want invalid signature rejection")
		}
	})
}

func signTestToken(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	header, err := json.Marshal(map[string]string{"alg": "RS256", "kid": "test-key", "typ": "JWT"})
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	content := base64.RawURLEncoding.EncodeToString(header) + "." + base64.RawURLEncoding.EncodeToString(payload)
	digest := sha256.Sum256([]byte(content))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return content + "." + base64.RawURLEncoding.EncodeToString(signature)
}

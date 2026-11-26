// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/config"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/server"
	ordershttpapi "github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/httpapi"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth/cognito"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth/fake"
)

type testKeyProvider struct {
	key *rsa.PublicKey
}

func (p testKeyProvider) VerifySignature(_ context.Context, raw string) ([]byte, error) {
	_, err := jwt.Parse(raw, func(*jwt.Token) (any, error) {
		return p.key, nil
	}, jwt.WithValidMethods([]string{"RS256"}))
	return nil, err
}

func TestLocalFakeExchangePreservesIncomingAuthentication(t *testing.T) {
	t.Setenv("EDGE_TOKEN_MODE", "fake")
	t.Setenv("DEPLOYMENT_ENVIRONMENT", "local")
	t.Setenv("OIDC_ISSUER", "https://issuer.example.com")
	t.Setenv("OIDC_CLIENT_ID", "edge-client")
	for _, name := range []string{"OIDC_EXCHANGE_CLIENT_ID", "OIDC_CLIENT_SECRET", "OIDC_ACTOR_CLIENT_ID", "OIDC_ACTOR_CLIENT_SECRET", "OIDC_SCOPES", "OIDC_AUDIENCE", "AWS_REGION"} {
		t.Setenv(name, "")
	}

	received := make(chan string, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		received <- r.Header.Get("Authorization")
		w.WriteHeader(http.StatusNoContent)
	}))
	defer upstream.Close()
	t.Setenv("ORDERS_URL", upstream.URL)

	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	exchanger, err := newTokenExchanger(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	authenticator, err := cognito.NewAuthenticator(cfg.OIDCIssuer, cfg.OIDCClientID, testKeyProvider{key: &key.PublicKey})
	if err != nil {
		t.Fatal(err)
	}
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	handler := server.NewHandler(target, authenticator, exchanger)

	invalid := httptest.NewRequest(http.MethodGet, "/api/v1/orders/123", nil)
	invalid.Header.Set("Authorization", "Bearer invalid")
	rejected := httptest.NewRecorder()
	handler.ServeHTTP(rejected, invalid)
	if rejected.Code != http.StatusUnauthorized {
		t.Fatalf("invalid token status = %d", rejected.Code)
	}
	select {
	case <-received:
		t.Fatal("invalid token was forwarded")
	default:
	}

	expiry := time.Now().Add(time.Hour).Unix()
	token, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss": cfg.OIDCIssuer, "sub": "user", "client_id": cfg.OIDCClientID,
		"token_use": "access", "scope": "orders/read", "exp": expiry,
	}).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	forged := httptest.NewRequest(http.MethodGet, "/api/v1/orders/123", nil)
	forged.Header.Set("Authorization", "Bearer "+token+"x")
	forgedResponse := httptest.NewRecorder()
	handler.ServeHTTP(forgedResponse, forged)
	if forgedResponse.Code != http.StatusUnauthorized {
		t.Fatalf("forged token status = %d", forgedResponse.Code)
	}
	select {
	case <-received:
		t.Fatal("forged token was forwarded")
	default:
	}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/orders/123", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusNoContent {
		t.Fatalf("status = %d", response.Code)
	}
	select {
	case token := <-received:
		if !strings.HasPrefix(token, "Bearer ") {
			t.Fatal("downstream request is missing a bearer token")
		}
		delegated := strings.TrimPrefix(token, "Bearer ")
		claims := jwt.MapClaims{}
		if _, _, err := jwt.NewParser().ParseUnverified(delegated, claims); err != nil {
			t.Fatalf("parse downstream token: %v", err)
		}
		if claims["sub"] != "user" || claims["scope"] != "orders/read" || int64(claims["exp"].(float64)) != expiry {
			t.Fatalf("unexpected downstream claims: %v", claims)
		}
	default:
		t.Fatal("request was not forwarded")
	}
}

func TestNewTokenExchangerRejectsInvalidMode(t *testing.T) {
	if _, err := newTokenExchanger(t.Context(), config.Config{TokenMode: "invalid"}); err == nil {
		t.Fatal("newTokenExchanger() accepted an invalid mode")
	}
}

func TestNewTokenExchangerUsesCognito(t *testing.T) {
	t.Setenv("AWS_REGION", "us-east-1")
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_CONFIG_FILE", filepath.Join(t.TempDir(), "missing-config"))
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", filepath.Join(t.TempDir(), "missing-credentials"))
	cfg := config.Config{
		TokenMode: "cognito", OIDCActorClientID: "actor", OIDCActorClientSecret: "actor-secret",
		OIDCExchangeClientID: "exchange", OIDCClientSecret: "exchange-secret",
		OIDCAudience: "orders", OIDCScopes: []string{"orders/read"},
	}

	exchanger, err := newTokenExchanger(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := exchanger.(*cognito.TokenExchanger); !ok {
		t.Fatalf("newTokenExchanger() returned %T, want Cognito exchanger", exchanger)
	}
}

func TestLocalDelegatedScopesEndToEnd(t *testing.T) {
	exchanger, err := fake.NewTokenExchanger()
	if err != nil {
		t.Fatal(err)
	}
	keys := httptest.NewServer(server.NewHandler(&url.URL{}, nil, exchanger))
	defer keys.Close()
	ordersAuthenticator, err := cognito.NewDelegatedAuthenticator(fake.Issuer, fake.ClientID, fake.Audience, oidc.NewRemoteKeySet(t.Context(), keys.URL+"/.well-known/jwks.json"))
	if err != nil {
		t.Fatal(err)
	}
	orders := httptest.NewServer(ordershttpapi.NewHandler(nil, ordersAuthenticator))
	defer orders.Close()
	ordersURL, err := url.Parse(orders.URL)
	if err != nil {
		t.Fatal(err)
	}
	userKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	edgeAuthenticator, err := cognito.NewAuthenticator("https://issuer.example.com", "client", testKeyProvider{key: &userKey.PublicKey})
	if err != nil {
		t.Fatal(err)
	}
	edge := server.NewHandler(ordersURL, edgeAuthenticator, exchanger)
	for _, tt := range []struct {
		name, scope, method, path string
		want                      int
	}{
		{"read allowed", "orders/read", "GET", "/api/v1/orders/invalid", http.StatusBadRequest},
		{"read cannot write", "orders/read", "POST", "/api/v1/orders", http.StatusForbidden},
		{"write allowed", "orders/write", "POST", "/api/v1/orders", http.StatusBadRequest},
		{"write cannot read", "orders/write", "GET", "/api/v1/orders/invalid", http.StatusForbidden},
		{"missing scope", "", "GET", "/api/v1/orders/invalid", http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			raw, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
				"iss": "https://issuer.example.com", "sub": "user", "client_id": "client",
				"token_use": "access", "scope": tt.scope, "exp": time.Now().Add(time.Hour).Unix(),
			}).SignedString(userKey)
			if err != nil {
				t.Fatal(err)
			}
			request := httptest.NewRequest(tt.method, tt.path, strings.NewReader("invalid"))
			request.Header.Set("Authorization", "Bearer "+raw)
			response := httptest.NewRecorder()
			edge.ServeHTTP(response, request)
			if response.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", response.Code, tt.want, response.Body)
			}
		})
	}
}

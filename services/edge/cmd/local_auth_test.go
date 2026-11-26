// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"testing"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/config"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/localauth"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth/fake"
)

func TestLocalClientTokenAuthentication(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("LOCALAPPDATA", cache)
	t.Setenv("XDG_CACHE_HOME", cache)
	authenticator, err := newAuthenticator(config.Config{LocalClientAuth: true})
	if err != nil {
		t.Fatal(err)
	}
	path, err := localauth.KeyPath()
	if err != nil {
		t.Fatal(err)
	}
	key, err := localauth.LoadKey(path)
	if err != nil {
		t.Fatal(err)
	}
	provider, err := fake.NewTokenProviderWithKey(localauth.ClientID, []string{"orders/read"}, key)
	if err != nil {
		t.Fatal(err)
	}
	token, err := provider.GetToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	identity, err := authenticator.Authenticate(t.Context(), token)
	if err != nil || identity == nil || identity.Subject != localauth.ClientID || len(identity.Scopes) != 1 || identity.Scopes[0] != "orders/read" {
		t.Fatalf("Authenticate() = %#v, %v", identity, err)
	}
	other, err := fake.NewTokenProvider(localauth.ClientID, []string{"orders/read"})
	if err != nil {
		t.Fatal(err)
	}
	forged, err := other.GetToken(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := authenticator.Authenticate(t.Context(), forged); err == nil {
		t.Fatal("token signed by another local key was accepted")
	}
}

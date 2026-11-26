// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"net/http"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/application/orders"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth"
)

type testAuthenticator struct{}

func (testAuthenticator) Authenticate(context.Context, string) (*auth.Identity, error) {
	return &auth.Identity{Subject: "test", Scopes: []string{"orders/read", "orders/write"}}, nil
}

func newTestHandler(create *orders.CreateOrder, get *orders.GetOrder, ping func(context.Context) error) http.Handler {
	handler := NewHandler(create, get, ping, testAuthenticator{})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer test")
		handler.ServeHTTP(w, r)
	})
}

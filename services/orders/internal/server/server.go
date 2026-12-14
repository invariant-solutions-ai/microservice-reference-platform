// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"net/http"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/application/orders"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth"
)

// NewHandler creates the HTTP handler for the Orders service.
func NewHandler(create *orders.CreateOrder, get *orders.GetOrder, ping func(context.Context) error, authenticator auth.Authenticator) http.Handler {
	mux := http.NewServeMux()
	// define your routes
	registerRoutes(mux, create, get, ping, authenticator)

	return mux
}

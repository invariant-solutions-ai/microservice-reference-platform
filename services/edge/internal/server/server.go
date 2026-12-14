// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"net/http"
	"net/url"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/middleware"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/routing"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth"
)

// maxRequestBody matches the Orders limit so oversized requests are rejected
// before they are forwarded.
const maxRequestBody = 64 << 10

// NewHandler creates the HTTP handler for the edge service.
func NewHandler(
	ordersURL *url.URL,
	authenticator middleware.Authenticator,
	tokenExchanger auth.TokenExchanger,
) http.Handler {
	root := http.NewServeMux()

	proxy := routing.NewReverseProxy(ordersURL)

	orders := routing.Orders(proxy)

	// define your routes
	registerHealthRoutes(root)
	if keys, ok := tokenExchanger.(interface {
		ServeJWKS(http.ResponseWriter, *http.Request)
	}); ok {
		root.HandleFunc("GET /.well-known/jwks.json", keys.ServeJWKS)
	}

	// Protect each route rather than the whole /api/ prefix so that unknown
	// routes never trigger a token exchange and telemetry records the route.
	registerAPIRoutes(root, middleware.Authentication(authenticator)(
		middleware.LimitBody(maxRequestBody)(
			middleware.Delegation(tokenExchanger)(orders),
		),
	))

	return root
}

// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"net/http"

	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/service"
)

func registerHealthRoutes(
	mux *http.ServeMux,
) {
	mux.HandleFunc("GET /health", service.Health)
	mux.HandleFunc("GET /ready", service.Ready)
}

func registerAPIRoutes(
	mux *http.ServeMux,
	orders http.Handler,
) {
	mux.Handle(
		"POST /api/v1/orders",
		orders,
	)

	mux.Handle(
		"GET /api/v1/orders/{orderId}",
		orders,
	)
}

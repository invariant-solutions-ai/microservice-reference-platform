// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"net/http"
	"slices"
	"strings"

	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/service"
)

func requireScope(authenticator auth.Authenticator, scope string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		scheme, token, ok := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
		token = strings.TrimSpace(token)
		if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" || authenticator == nil {
			w.Header().Set("WWW-Authenticate", "Bearer")
			service.WriteProblem(w, http.StatusUnauthorized, "authentication required")
			return
		}
		identity, err := authenticator.Authenticate(r.Context(), token)
		if err != nil || identity == nil {
			w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
			service.WriteProblem(w, http.StatusUnauthorized, "invalid bearer token")
			return
		}
		if !slices.Contains(identity.Scopes, scope) {
			w.Header().Set("WWW-Authenticate", `Bearer error="insufficient_scope", scope="`+scope+`"`)
			service.WriteProblem(w, http.StatusForbidden, "insufficient scope")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package middleware

import (
	"net/http"

	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/service"
)

// LimitBody rejects requests that declare a body larger than limit and caps
// bodies of unknown length while they are read.
func LimitBody(limit int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.ContentLength > limit {
				service.WriteProblem(w, http.StatusRequestEntityTooLarge, "request body too large")
				return
			}
			request := r.Clone(r.Context())
			request.Body = http.MaxBytesReader(w, r.Body, limit)
			next.ServeHTTP(w, request)
		})
	}
}

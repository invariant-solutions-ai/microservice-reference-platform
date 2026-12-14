// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/application/orders"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/domain/order"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/service"
)

func getOrder(
	get *orders.GetOrder,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := uuid.Parse(r.PathValue("orderId"))
		if err != nil {
			err := fmt.Errorf(
				"%w: %v",
				order.ErrInvalidOrderID,
				err,
			)
			handleGetOrderError(r.Context(), w, err)
			return
		}

		order, err := get.Execute(r.Context(), callerSubject(r.Context()), id)
		if err != nil {
			handleGetOrderError(r.Context(), w, err)
			return
		}

		response := newOrderResponse(order)

		w.Header().Set(
			"Content-Type",
			"application/json",
		)
		w.WriteHeader(http.StatusOK)

		_ = json.NewEncoder(w).Encode(response)
	}
}

func handleGetOrderError(
	ctx context.Context,
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, order.ErrInvalidOrderID):
		service.WriteProblem(
			w,
			http.StatusBadRequest,
			err.Error(),
		)

	case errors.Is(err, order.ErrOrderNotFound):
		service.WriteProblem(
			w,
			http.StatusNotFound,
			err.Error(),
		)

	case errors.Is(err, context.DeadlineExceeded):
		slog.ErrorContext(ctx, "get order timed out", "error", err)
		service.WriteProblem(w, http.StatusServiceUnavailable, "order retrieval timed out")

	default:
		slog.ErrorContext(ctx, "failed to get order", "error", err)
		service.WriteProblem(
			w,
			http.StatusInternalServerError,
			"Internal server error",
		)
		return
	}
}

// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/application/orders"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/domain/order"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/service"
)

// maxRequestBody comfortably fits an order with the maximum number of items.
const maxRequestBody = 64 << 10

func createOrder(
	create *orders.CreateOrder,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request createOrderRequest

		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBody))
		err := decoder.Decode(&request)
		if err == nil {
			// Require exactly one JSON value.
			if err = decoder.Decode(&struct{}{}); err == io.EOF {
				err = nil
			} else if err == nil {
				err = errors.New("unexpected trailing JSON value")
			}
		}
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				service.WriteProblem(w, http.StatusRequestEntityTooLarge, "request body too large")
				return
			}
			service.WriteProblem(w, http.StatusBadRequest, "invalid request body")
			return
		}

		items := make(
			[]orders.CreateItem,
			len(request.Items),
		)

		for i, item := range request.Items {
			items[i] = orders.CreateItem{
				ProductID: item.ProductID,
				Quantity:  item.Quantity,
			}
		}

		created, err := create.Execute(
			r.Context(),
			orders.CreateRequest{
				Owner:      callerSubject(r.Context()),
				CustomerID: request.CustomerID,
				Items:      items,
			},
		)
		if err != nil {
			handleCreateOrderError(r.Context(), w, err)
			return
		}

		response := newOrderResponse(created)

		w.Header().Set(
			"Content-Type",
			"application/json",
		)
		w.WriteHeader(http.StatusCreated)

		_ = json.NewEncoder(w).Encode(response)
	}
}

func handleCreateOrderError(
	ctx context.Context,
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, order.ErrCustomerIDRequired):
		service.WriteProblem(
			w,
			http.StatusBadRequest,
			err.Error(),
		)

	case errors.Is(err, order.ErrItemsRequired):
		service.WriteProblem(
			w,
			http.StatusBadRequest,
			err.Error(),
		)

	case errors.Is(err, order.ErrTooManyItems):
		service.WriteProblem(w, http.StatusBadRequest, err.Error())

	case errors.Is(err, order.ErrProductIDRequired):
		service.WriteProblem(
			w,
			http.StatusBadRequest,
			err.Error(),
		)

	case errors.Is(err, order.ErrInvalidQuantity):
		service.WriteProblem(
			w,
			http.StatusBadRequest,
			err.Error(),
		)

	case errors.Is(err, order.ErrOrderAlreadyExists):
		service.WriteProblem(
			w,
			http.StatusConflict,
			err.Error(),
		)

	case errors.Is(err, context.DeadlineExceeded):
		slog.ErrorContext(ctx, "create order timed out", "error", err)
		service.WriteProblem(w, http.StatusServiceUnavailable, "order creation timed out; its outcome is unknown")

	default:
		slog.ErrorContext(ctx, "failed to create order", "error", err)
		service.WriteProblem(
			w,
			http.StatusInternalServerError,
			"unable to create order",
		)
	}
}

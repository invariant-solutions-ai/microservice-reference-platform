// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package memory

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/domain/order"
)

func TestUpdateStatus(t *testing.T) {
	repo := NewOrderRepository()
	o, err := order.New(uuid.New(), "user-a", uuid.New(), []order.Item{{ProductID: uuid.New(), Quantity: 1}}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Save(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	for _, status := range []order.Status{
		order.StatusPending, order.StatusQueued, order.StatusProcessing, order.StatusCompleted,
		order.StatusCancelled, order.StatusQueuingFailed, order.StatusProcessingFailed, order.StatusUndetermined,
	} {
		if err := repo.UpdateStatus(t.Context(), o.OrderID, status); err != nil {
			t.Fatalf("UpdateStatus(%q): %v", status, err)
		}
		got, err := repo.Get(t.Context(), o.OrderID)
		if err != nil || got.Status != status {
			t.Fatalf("Get() after UpdateStatus(%q) = %v, %v", status, got, err)
		}
	}
	if err := repo.UpdateStatus(t.Context(), o.OrderID, "invalid"); !errors.Is(err, order.ErrInvalidStatus) {
		t.Fatalf("invalid status error = %v", err)
	}
	if err := repo.UpdateStatus(t.Context(), uuid.New(), order.StatusPending); !errors.Is(err, order.ErrOrderNotFound) {
		t.Fatalf("missing order error = %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := repo.UpdateStatus(ctx, o.OrderID, order.StatusPending); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled context error = %v", err)
	}
	got, err := repo.Get(t.Context(), o.OrderID)
	if err != nil || got.Status != order.StatusUndetermined || o.Status != order.StatusPending {
		t.Fatalf("unexpected status after failed updates: stored = %v, original = %v, error = %v", got, o.Status, err)
	}
}

// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package order

import (
	"time"

	"github.com/google/uuid"
)

const (
	maxItems        = 100
	maxItemQuantity = 1000
)

type Item struct {
	ProductID uuid.UUID
	Quantity  int
}

type Order struct {
	OrderID uuid.UUID
	// Owner is the authenticated subject that created the order. It controls
	// access; CustomerID is caller-supplied data and does not.
	Owner      string
	CustomerID uuid.UUID
	Items      []Item
	Status     Status
	CreatedAt  time.Time
}

func New(id uuid.UUID, owner string, customerID uuid.UUID, items []Item, createdAt time.Time) (*Order, error) {
	if owner == "" {
		return nil, ErrOwnerRequired
	}
	if customerID == uuid.Nil {
		return nil, ErrCustomerIDRequired
	}
	if len(items) == 0 {
		return nil, ErrItemsRequired
	}
	if len(items) > maxItems {
		return nil, ErrTooManyItems
	}
	for _, item := range items {
		if item.ProductID == uuid.Nil {
			return nil, ErrProductIDRequired
		}
		if item.Quantity <= 0 || item.Quantity > maxItemQuantity {
			return nil, ErrInvalidQuantity
		}
	}
	return &Order{
		OrderID:    id,
		Owner:      owner,
		CustomerID: customerID,
		Items:      append([]Item(nil), items...),
		Status:     StatusPending,
		// PostgreSQL stores microseconds; match it so reads equal the created order.
		CreatedAt: createdAt.UTC().Truncate(time.Microsecond),
	}, nil
}

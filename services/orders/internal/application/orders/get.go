// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package orders

import (
	"context"

	"github.com/google/uuid"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/domain/order"
)

type GetOrder struct {
	repository order.Repository
}

func NewGetOrder(repository order.Repository) *GetOrder {
	return &GetOrder{
		repository: repository,
	}
}

// Execute returns an order belonging to owner. Another owner's order is reported
// as not found so that callers cannot discover which order IDs exist.
func (g *GetOrder) Execute(
	ctx context.Context,
	owner string,
	orderID uuid.UUID,
) (*order.Order, error) {
	o, err := g.repository.Get(ctx, orderID)
	if err != nil {
		return nil, err
	}
	if o.Owner != owner {
		return nil, order.ErrOrderNotFound
	}
	return o, nil
}

// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/contracts/events"
)

type Outbox struct {
	pool *pgxpool.Pool
}

func NewOutbox(pool *pgxpool.Pool) *Outbox {
	return &Outbox{pool: pool}
}

// PublishPending passes up to limit unpublished events to publish and marks them
// published if it succeeds. It returns the number of events published.
//
// Rows stay locked while publish runs, so concurrent publishers skip them and a
// crash releases them. An event is published again if the process stops after
// publish succeeds but before the transaction commits.
func (o *Outbox) PublishPending(
	ctx context.Context,
	limit int,
	publish func(context.Context, []events.OrderCreated) error,
) (int, error) {
	var pending []events.OrderCreated
	err := pgx.BeginFunc(ctx, o.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT event_id, order_id, event_type, schema_version, occurred_at, COALESCE(trace_id, '')
			FROM order_outbox
			WHERE published_at IS NULL
			ORDER BY occurred_at, event_id
			LIMIT $1
			FOR UPDATE SKIP LOCKED`, limit)
		if err != nil {
			return fmt.Errorf("select pending events: %w", err)
		}
		pending, err = pgx.CollectRows(rows, scanOrderCreated)
		if err != nil {
			return fmt.Errorf("read pending events: %w", err)
		}
		if len(pending) == 0 {
			return nil
		}

		if err := publish(ctx, pending); err != nil {
			return fmt.Errorf("publish events: %w", err)
		}

		ids := make([]string, len(pending))
		for i, event := range pending {
			ids[i] = event.EventID
		}
		if _, err := tx.Exec(ctx, "UPDATE order_outbox SET published_at = now() WHERE event_id = ANY($1::uuid[])", ids); err != nil {
			return fmt.Errorf("mark events published: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(pending), nil
}

func scanOrderCreated(row pgx.CollectableRow) (events.OrderCreated, error) {
	var event events.OrderCreated
	var eventID, orderID uuid.UUID
	err := row.Scan(&eventID, &orderID, &event.EventType, &event.SchemaVersion, &event.OccurredAt, &event.TraceID)
	event.EventID, event.OrderID = eventID.String(), orderID.String()
	event.OccurredAt = event.OccurredAt.UTC()
	return event, err
}

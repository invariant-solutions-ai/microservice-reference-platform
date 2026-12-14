// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/contracts/events"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/domain/order"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/trace"
)

func TestSaveCreatesPendingOrderAndOutboxEvent(t *testing.T) {
	t.Parallel()
	repo, pool := testRepository(t)
	o := testOrder(t)
	if err := repo.Save(t.Context(), o); err != nil {
		t.Fatal(err)
	}

	got, err := repo.Get(t.Context(), o.OrderID)
	if err != nil || got.Status != order.StatusPending {
		t.Fatalf("Get() = %v, %v; want pending order", got, err)
	}
	var eventID uuid.UUID
	var eventType string
	var version int
	var traceID *string
	var occurredAt time.Time
	err = pool.QueryRow(t.Context(), `
		SELECT event_id, event_type, schema_version, occurred_at, trace_id
		FROM order_outbox WHERE order_id = $1 AND published_at IS NULL`, o.OrderID).
		Scan(&eventID, &eventType, &version, &occurredAt, &traceID)
	if err != nil {
		t.Fatal(err)
	}
	if eventID == uuid.Nil || eventType != events.OrderCreatedEventType ||
		version != events.OrderCreatedSchemaVersion || !occurredAt.Equal(o.CreatedAt) || traceID != nil {
		t.Fatalf("unexpected outbox metadata: %s, %q, %d, %v, %v", eventID, eventType, version, occurredAt, traceID)
	}
	var payloadColumns int
	if err := pool.QueryRow(t.Context(), `
		SELECT count(*) FROM information_schema.columns
		WHERE table_schema = current_schema() AND table_name = 'order_outbox' AND column_name = 'payload'`).
		Scan(&payloadColumns); err != nil {
		t.Fatal(err)
	}
	if payloadColumns != 0 {
		t.Fatal("outbox must not store a payload")
	}
	assertRowCounts(t, pool, o.OrderID, eventID, 1, len(o.Items), 1)
}

func TestSaveStoresActiveTraceID(t *testing.T) {
	t.Parallel()
	repo, pool := testRepository(t)
	o := testOrder(t)
	traceID, err := trace.TraceIDFromHex("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	if err != nil {
		t.Fatal(err)
	}
	spanID, err := trace.SpanIDFromHex("bbbbbbbbbbbbbbbb")
	if err != nil {
		t.Fatal(err)
	}
	ctx := trace.ContextWithSpanContext(t.Context(), trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: traceID, SpanID: spanID,
	}))
	if err := repo.Save(ctx, o); err != nil {
		t.Fatal(err)
	}
	var storedTraceID string
	if err := pool.QueryRow(t.Context(), "SELECT trace_id FROM order_outbox WHERE order_id = $1", o.OrderID).
		Scan(&storedTraceID); err != nil {
		t.Fatal(err)
	}
	if storedTraceID != traceID.String() {
		t.Fatalf("trace ID = %q, want %q", storedTraceID, traceID)
	}
}

func TestOrderOutboxRejectsDuplicateOrderID(t *testing.T) {
	t.Parallel()
	repo, pool := testRepository(t)
	o := testOrder(t)
	if err := repo.Save(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	otherEventID := uuid.New()
	_, err := pool.Exec(t.Context(), `
		INSERT INTO order_outbox (event_id, order_id, event_type, schema_version, occurred_at)
		SELECT $1, order_id, event_type, schema_version, occurred_at
		FROM order_outbox WHERE order_id = $2`, otherEventID, o.OrderID)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != uniqueViolationCode || pgErr.ConstraintName != "order_outbox_order_id_key" {
		t.Fatalf("duplicate order ID error = %v", err)
	}
	assertRowCounts(t, pool, o.OrderID, otherEventID, 1, len(o.Items), 0)
}

func TestCreateOrderWithEventRollsBackOnInvalidTraceID(t *testing.T) {
	t.Parallel()
	_, pool := testRepository(t)
	for _, invalid := range []string{"not-a-trace-id", "00000000000000000000000000000000"} {
		o, eventID := testOrder(t), uuid.New()
		o.OrderID = uuid.New()
		items := fmt.Sprintf(`[{"product_id":%q,"quantity":1}]`, o.Items[0].ProductID.String())
		_, err := pool.Exec(t.Context(), "CALL create_order_with_event($1, $2, $3, $4::jsonb, $5, $6, $7)",
			o.OrderID, o.Owner, o.CustomerID, items, o.CreatedAt, eventID, invalid)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.ConstraintName != "order_outbox_trace_id_check" {
			t.Fatalf("invalid trace ID error = %v", err)
		}
		assertRowCounts(t, pool, o.OrderID, eventID, 0, 0, 0)
	}
}

func TestCreateOrderWithEventRollsBackOnEventIDConflict(t *testing.T) {
	t.Parallel()
	_, pool := testRepository(t)
	first, second := testOrder(t), testOrder(t)
	second.OrderID = uuid.New()
	eventID := uuid.New()
	if err := callCreateOrder(t, pool, first, eventID, 1); err != nil {
		t.Fatal(err)
	}
	err := callCreateOrder(t, pool, second, eventID, 1)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != uniqueViolationCode || pgErr.ConstraintName != "order_outbox_pkey" {
		t.Fatalf("duplicate event ID error = %v", err)
	}
	if errors.Is(translateSaveError(second.OrderID, err), order.ErrOrderAlreadyExists) {
		t.Fatal("event ID conflict was mistaken for an order ID conflict")
	}
	assertRowCounts(t, pool, second.OrderID, eventID, 0, 0, 1)
	assertRowCounts(t, pool, first.OrderID, eventID, 1, 1, 1)
}

func TestSaveRejectsNonPendingOrders(t *testing.T) {
	t.Parallel()
	repo, pool := testRepository(t)
	o := testOrder(t)
	o.Status = order.StatusCompleted
	if err := repo.Save(t.Context(), o); !errors.Is(err, order.ErrInvalidStatus) {
		t.Fatalf("Save error = %v, want invalid status", err)
	}
	assertRowCounts(t, pool, o.OrderID, uuid.Nil, 0, 0, 0)
}

func TestCreateOrderWithEventRollsBackOnOrderOrItemFailure(t *testing.T) {
	t.Parallel()
	_, pool := testRepository(t)
	o := testOrder(t)
	eventID := uuid.New()
	if err := callCreateOrder(t, pool, o, eventID, 0); err == nil {
		t.Fatal("invalid item unexpectedly succeeded")
	}
	assertRowCounts(t, pool, o.OrderID, eventID, 0, 0, 0)

	if err := callCreateOrder(t, pool, o, eventID, 1); err != nil {
		t.Fatal(err)
	}
	otherEventID := uuid.New()
	if err := callCreateOrder(t, pool, o, otherEventID, 1); err == nil {
		t.Fatal("duplicate order unexpectedly succeeded")
	}
	assertRowCounts(t, pool, o.OrderID, otherEventID, 1, 1, 0)
}

func TestCreateOrderWithEventParticipatesInCallerTransaction(t *testing.T) {
	t.Parallel()
	_, pool := testRepository(t)
	o, eventID := testOrder(t), uuid.New()
	tx, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	items := fmt.Sprintf(`[{"product_id":%q,"quantity":1}]`, o.Items[0].ProductID.String())
	if _, err := tx.Exec(t.Context(), "CALL create_order_with_event($1, $2, $3, $4::jsonb, $5, $6)", o.OrderID, o.Owner, o.CustomerID, items, o.CreatedAt, eventID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertRowCounts(t, pool, o.OrderID, eventID, 0, 0, 0)
}

func callCreateOrder(t *testing.T, pool *pgxpool.Pool, o *order.Order, eventID uuid.UUID, quantity int) error {
	t.Helper()
	items := fmt.Sprintf(`[{"product_id":%q,"quantity":%d}]`, o.Items[0].ProductID.String(), quantity)
	_, err := pool.Exec(t.Context(), "CALL create_order_with_event($1, $2, $3, $4::jsonb, $5, $6)",
		o.OrderID, o.Owner, o.CustomerID, items, o.CreatedAt, eventID)
	return err
}

func assertRowCounts(t *testing.T, pool *pgxpool.Pool, orderID, eventID uuid.UUID, orders, items, events int) {
	t.Helper()
	var gotOrders, gotItems, gotEvents int
	err := pool.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM orders WHERE order_id = $1),
		       (SELECT count(*) FROM order_items WHERE order_id = $1),
		       (SELECT count(*) FROM order_outbox WHERE event_id = $2)`,
		orderID, eventID).Scan(&gotOrders, &gotItems, &gotEvents)
	if err != nil {
		t.Fatal(err)
	}
	if gotOrders != orders || gotItems != items || gotEvents != events {
		t.Fatalf("row counts = %d orders, %d items, %d events; want %d, %d, %d",
			gotOrders, gotItems, gotEvents, orders, items, events)
	}
}

func TestPublishPending(t *testing.T) {
	t.Parallel()
	repo, pool := testRepository(t)
	store := NewOutbox(pool)
	o := testOrder(t)
	if err := repo.Save(t.Context(), o); err != nil {
		t.Fatal(err)
	}

	// A failed publish leaves the event pending.
	failure := errors.New("broker unavailable")
	if count, err := store.PublishPending(t.Context(), 10, func(context.Context, []events.OrderCreated) error { return failure }); count != 0 || !errors.Is(err, failure) {
		t.Fatalf("PublishPending() = %d, %v; want the publish error", count, err)
	}

	var got []events.OrderCreated
	count, err := store.PublishPending(t.Context(), 10, func(ctx context.Context, batch []events.OrderCreated) error {
		got = batch
		// A concurrent publisher skips rows that are being published.
		if n, err := store.PublishPending(ctx, 10, func(context.Context, []events.OrderCreated) error {
			return errors.New("event was claimed twice")
		}); n != 0 || err != nil {
			t.Errorf("concurrent PublishPending() = %d, %v; want nothing claimed", n, err)
		}
		return nil
	})
	if err != nil || count != 1 || len(got) != 1 {
		t.Fatalf("PublishPending() = %d, %v; events = %v", count, err, got)
	}
	if got[0].EventID == "" || got[0].OrderID != o.OrderID.String() || got[0].EventType != events.OrderCreatedEventType ||
		got[0].SchemaVersion != events.OrderCreatedSchemaVersion || !got[0].OccurredAt.Equal(o.CreatedAt) || got[0].TraceID != "" {
		t.Errorf("unexpected event: %+v", got[0])
	}

	if count, err := store.PublishPending(t.Context(), 10, func(context.Context, []events.OrderCreated) error {
		return errors.New("event was published twice")
	}); count != 0 || err != nil {
		t.Fatalf("second PublishPending() = %d, %v; want no pending events", count, err)
	}
}

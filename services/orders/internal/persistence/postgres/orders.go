// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/domain/order"
)

const uniqueViolationCode = "23505"

type OrderRepository struct {
	pool     *pgxpool.Pool
	duration metric.Float64Histogram
	failures metric.Int64Counter
}

var _ order.Repository = (*OrderRepository)(nil)

func NewOrderRepository(
	pool *pgxpool.Pool,
) *OrderRepository {
	meter := otel.Meter("services/orders/postgres")
	duration, err := meter.Float64Histogram("orders.postgresql.operation.duration", metric.WithUnit("s"), metric.WithDescription("Orders PostgreSQL repository operation duration"),
		metric.WithExplicitBucketBoundaries(0.005, 0.01, 0.025, 0.05, 0.075, 0.1, 0.25, 0.5, 0.75, 1, 2.5, 5, 7.5, 10))
	if err != nil {
		otel.Handle(err)
		duration = noop.Float64Histogram{}
	}
	failures, err := meter.Int64Counter("orders.postgresql.operation.failures", metric.WithDescription("Failed Orders PostgreSQL repository operations"))
	if err != nil {
		otel.Handle(err)
		failures = noop.Int64Counter{}
	}
	return &OrderRepository{
		pool: pool, duration: duration, failures: failures,
	}
}

func (r *OrderRepository) Save(
	ctx context.Context,
	o *order.Order,
) (saveErr error) {
	start := time.Now()
	defer func() { r.recordOperation(ctx, "save", start, saveErr) }()
	if err := ctx.Err(); err != nil {
		return err
	}
	if o.Status != order.StatusPending {
		return fmt.Errorf("%w: new orders must be pending", order.ErrInvalidStatus)
	}

	items := make([]struct {
		ProductID uuid.UUID `json:"product_id"`
		Quantity  int       `json:"quantity"`
	}, len(o.Items))
	for i, item := range o.Items {
		items[i].ProductID = item.ProductID
		items[i].Quantity = item.Quantity
	}
	encodedItems, err := json.Marshal(items)
	if err != nil {
		return fmt.Errorf("encode order items: %w", err)
	}

	var traceID any
	if spanContext := trace.SpanContextFromContext(ctx); spanContext.IsValid() {
		traceID = spanContext.TraceID().String()
	}
	_, err = r.pool.Exec(ctx, "CALL create_order_with_event($1, $2, $3, $4::jsonb, $5, $6, $7)",
		o.OrderID, o.Owner, o.CustomerID, encodedItems, o.CreatedAt, uuid.New(), traceID)
	if err != nil {
		return translateSaveError(
			o.OrderID,
			err,
		)
	}

	return nil
}

func (r *OrderRepository) Get(
	ctx context.Context,
	orderID uuid.UUID,
) (_ *order.Order, getErr error) {
	start := time.Now()
	defer func() { r.recordOperation(ctx, "get", start, getErr) }()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var row orderRow

	err := r.pool.QueryRow(
		ctx,
		`
		SELECT
			order_id,
			owner_subject,
			customer_id,
			status,
			created_at
		FROM orders
		WHERE order_id = $1
		`,
		orderID,
	).Scan(
		&row.OrderID,
		&row.Owner,
		&row.CustomerID,
		&row.Status,
		&row.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, order.ErrOrderNotFound
		}

		return nil, fmt.Errorf(
			"select order %s: %w",
			orderID,
			err,
		)
	}

	rows, err := r.pool.Query(
		ctx,
		`
		SELECT
			product_id,
			quantity
		FROM order_items
		WHERE order_id = $1
		ORDER BY line_number
		`,
		orderID,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"select items for order %s: %w",
			orderID,
			err,
		)
	}
	defer rows.Close()

	itemRows := make(
		[]orderItemRow,
		0,
	)

	for rows.Next() {
		var itemRow orderItemRow

		if err := rows.Scan(
			&itemRow.ProductID,
			&itemRow.Quantity,
		); err != nil {
			return nil, fmt.Errorf(
				"scan item for order %s: %w",
				orderID,
				err,
			)
		}

		itemRows = append(
			itemRows,
			itemRow,
		)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf(
			"iterate items for order %s: %w",
			orderID,
			err,
		)
	}

	o, err := toDomainOrder(
		row,
		itemRows,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"map order %s: %w",
			orderID,
			err,
		)
	}

	return o, nil
}

func (r *OrderRepository) UpdateStatus(ctx context.Context, id uuid.UUID, status order.Status) (updateErr error) {
	start := time.Now()
	defer func() { r.recordOperation(ctx, "update_status", start, updateErr) }()
	if err := ctx.Err(); err != nil {
		return err
	}
	if !status.Valid() {
		return fmt.Errorf("%w: %q", order.ErrInvalidStatus, status)
	}

	_, err := r.pool.Exec(ctx, "CALL update_order_status($1, $2)", id, string(status))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "P0002" {
			return fmt.Errorf("%w: %s", order.ErrOrderNotFound, id)
		}
		return fmt.Errorf("update status for order %s: %w", id, err)
	}
	return nil
}

func (r *OrderRepository) Ping(ctx context.Context) (pingErr error) {
	start := time.Now()
	defer func() { r.recordOperation(ctx, "ping", start, pingErr) }()
	return r.pool.Ping(ctx)
}

func (r *OrderRepository) recordOperation(ctx context.Context, operation string, start time.Time, err error) {
	result := "success"
	switch {
	case errors.Is(err, order.ErrOrderNotFound):
		result = "not_found"
	case errors.Is(err, order.ErrOrderAlreadyExists):
		result = "conflict"
	case err != nil:
		result = "error"
	}
	attrs := metric.WithAttributes(
		attribute.String("db.system.name", "postgresql"),
		attribute.String("db.operation.name", operation),
		attribute.String("result", result),
	)
	r.duration.Record(ctx, time.Since(start).Seconds(), attrs)
	if err != nil && result != "not_found" {
		r.failures.Add(ctx, 1, attrs)
	}
}

func translateSaveError(
	orderID uuid.UUID,
	err error,
) error {
	var postgresError *pgconn.PgError

	if errors.As(err, &postgresError) &&
		postgresError.Code == uniqueViolationCode &&
		postgresError.ConstraintName == "orders_pkey" {
		return fmt.Errorf(
			"%w: %s",
			order.ErrOrderAlreadyExists,
			orderID,
		)
	}

	return fmt.Errorf(
		"save order %s: %w",
		orderID,
		err,
	)
}

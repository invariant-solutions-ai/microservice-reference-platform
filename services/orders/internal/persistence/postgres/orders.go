// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"context"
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

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf(
			"begin save order transaction: %w",
			err,
		)
	}

	defer func() {
		_ = tx.Rollback(ctx)
	}()

	_, err = tx.Exec(
		ctx,
		`
		INSERT INTO orders (
			order_id,
			customer_id,
			status,
			created_at
		)
		VALUES ($1, $2, $3, $4)
		`,
		o.OrderID,
		o.CustomerID,
		string(o.Status),
		o.CreatedAt,
	)
	if err != nil {
		return translateSaveError(
			o.OrderID,
			err,
		)
	}

	for _, item := range o.Items {
		_, err = tx.Exec(
			ctx,
			`
			INSERT INTO order_items (
				order_id,
				product_id,
				quantity
			)
			VALUES ($1, $2, $3)
			`,
			o.OrderID,
			item.ProductID,
			item.Quantity,
		)
		if err != nil {
			return fmt.Errorf(
				"insert item for order %s: %w",
				o.OrderID,
				err,
			)
		}
	}

	if err := tx.Commit(ctx); err != nil {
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
			customer_id,
			status,
			created_at
		FROM orders
		WHERE order_id = $1
		`,
		orderID,
	).Scan(
		&row.OrderID,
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
		ORDER BY product_id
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
		postgresError.Code == uniqueViolationCode {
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

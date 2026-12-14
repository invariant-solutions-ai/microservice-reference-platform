// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

// Package outbox publishes committed order events.
package outbox

import (
	"context"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/metric/noop"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/contracts/events"
)

const (
	batchSize    = 100
	batchTimeout = 10 * time.Second
	pollInterval = time.Second
	maxBackoff   = 30 * time.Second
)

type Store interface {
	PublishPending(ctx context.Context, limit int, publish func(context.Context, []events.OrderCreated) error) (int, error)
}

type Producer interface {
	Publish(context.Context, []events.OrderCreated) error
}

type Publisher struct {
	store     Store
	producer  Producer
	published metric.Int64Counter
	failures  metric.Int64Counter
	wait      func(context.Context, time.Duration)
}

func NewPublisher(store Store, producer Producer) *Publisher {
	return &Publisher{
		store:     store,
		producer:  producer,
		published: counter("orders.outbox.published", "Order events published from the outbox"),
		failures:  counter("orders.outbox.publish.failures", "Failed outbox publish batches"),
		wait:      wait,
	}
}

// Run publishes events until ctx is canceled. Failed batches stay in the outbox
// and are retried indefinitely with exponential backoff.
func (p *Publisher) Run(ctx context.Context) error {
	slog.InfoContext(ctx, "outbox publisher started")
	backoff := pollInterval
	for ctx.Err() == nil {
		count, err := p.publishBatch(ctx)
		switch {
		case ctx.Err() != nil:
		case err != nil:
			p.failures.Add(ctx, 1)
			slog.ErrorContext(ctx, "failed to publish outbox batch", "error", err, "retry_in", backoff.String())
			p.wait(ctx, backoff)
			backoff = min(backoff*2, maxBackoff)
			continue
		case count < batchSize:
			p.wait(ctx, pollInterval)
		}
		backoff = pollInterval
	}
	slog.Info("outbox publisher stopped")
	return nil
}

func (p *Publisher) publishBatch(ctx context.Context) (int, error) {
	batchCtx, cancel := context.WithTimeout(ctx, batchTimeout)
	defer cancel()
	count, err := p.store.PublishPending(batchCtx, batchSize, p.producer.Publish)
	if err == nil && count > 0 {
		p.published.Add(ctx, int64(count))
		slog.InfoContext(ctx, "published order events", "count", count)
	}
	return count, err
}

func wait(ctx context.Context, d time.Duration) {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
	}
}

func counter(name, description string) metric.Int64Counter {
	c, err := otel.Meter("services/orders/outbox").Int64Counter(name, metric.WithDescription(description))
	if err != nil {
		otel.Handle(err)
		return noop.Int64Counter{}
	}
	return c
}

// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package outbox

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/contracts/events"
)

type result struct {
	count int
	err   error
}

// scriptedStore returns each result in turn, then cancels the publisher.
type scriptedStore struct {
	results []result
	cancel  context.CancelFunc
}

func (s *scriptedStore) PublishPending(ctx context.Context, _ int, publish func(context.Context, []events.OrderCreated) error) (int, error) {
	if _, ok := ctx.Deadline(); !ok {
		return 0, errors.New("batch has no deadline")
	}
	if len(s.results) == 0 {
		s.cancel()
		return 0, ctx.Err()
	}
	next := s.results[0]
	s.results = s.results[1:]
	if err := publish(ctx, nil); err != nil {
		return 0, err
	}
	return next.count, next.err
}

type nopProducer struct{}

func (nopProducer) Publish(context.Context, []events.OrderCreated) error { return nil }

func TestPublisherPollsDrainsAndBacksOff(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	failure := errors.New("broker unavailable")
	store := &scriptedStore{cancel: cancel, results: []result{
		{count: batchSize}, // a full batch is followed immediately by the next
		{count: 1},
		{err: failure}, {err: failure}, {err: failure},
		{count: 0}, // success resets the backoff
		{err: failure},
	}}
	publisher := NewPublisher(store, nopProducer{})
	var waits []time.Duration
	publisher.wait = func(_ context.Context, d time.Duration) { waits = append(waits, d) }

	if err := publisher.Run(ctx); err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{time.Second, time.Second, 2 * time.Second, 4 * time.Second, time.Second, time.Second}
	if !slices.Equal(waits, want) {
		t.Fatalf("waits = %v, want %v", waits, want)
	}
}

func TestWaitStopsOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	done := make(chan struct{})
	go func() { wait(ctx, time.Hour); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("wait ignored cancellation")
	}
}

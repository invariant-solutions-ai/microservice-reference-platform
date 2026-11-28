// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package postgres

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/orders/internal/domain/order"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func testMetrics(t *testing.T) *sdkmetric.ManualReader {
	t.Helper()
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	previous := otel.GetMeterProvider()
	otel.SetMeterProvider(provider)
	t.Cleanup(func() {
		otel.SetMeterProvider(previous)
		_ = provider.Shutdown(context.Background())
	})
	return reader
}

func collectOperationMetrics(t *testing.T, reader *sdkmetric.ManualReader) (map[string]uint64, map[string]int64) {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	durations, failures := map[string]uint64{}, map[string]int64{}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			switch values := m.Data.(type) {
			case metricdata.Histogram[float64]:
				if m.Name != "orders.postgresql.operation.duration" || m.Unit != "s" {
					t.Fatalf("unexpected histogram %q unit %q", m.Name, m.Unit)
				}
				for _, point := range values.DataPoints {
					key := operationAttributes(t, point.Attributes)
					durations[key] += point.Count
					if point.Sum < 0 {
						t.Errorf("negative duration: %v", point.Sum)
					}
				}
			case metricdata.Sum[int64]:
				if m.Name != "orders.postgresql.operation.failures" {
					t.Fatalf("unexpected counter %q", m.Name)
				}
				for _, point := range values.DataPoints {
					failures[operationAttributes(t, point.Attributes)] += point.Value
				}
			default:
				t.Fatalf("unexpected metric %q type %T", m.Name, m.Data)
			}
		}
	}
	return durations, failures
}

func operationAttributes(t *testing.T, attrs attribute.Set) string {
	t.Helper()
	if attrs.Len() != 3 {
		t.Fatalf("unexpected attributes %v", attrs)
	}
	system, hasSystem := attrs.Value("db.system.name")
	op, hasOp := attrs.Value("db.operation.name")
	result, hasResult := attrs.Value("result")
	if !hasSystem || !hasOp || !hasResult || system.AsString() != "postgresql" {
		t.Fatalf("unexpected attributes %v", attrs)
	}
	return fmt.Sprintf("%s/%s", op.AsString(), result.AsString())
}

func TestCanceledOperationMetrics(t *testing.T) {
	reader := testMetrics(t)
	repo := NewOrderRepository(nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := repo.Save(ctx, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("Save error = %v", err)
	}
	if _, err := repo.Get(ctx, uuid.New()); !errors.Is(err, context.Canceled) {
		t.Fatalf("Get error = %v", err)
	}
	durations, failures := collectOperationMetrics(t, reader)
	if len(durations) != 2 || durations["save/error"] != 1 || durations["get/error"] != 1 ||
		len(failures) != 2 || failures["save/error"] != 1 || failures["get/error"] != 1 {
		t.Fatalf("durations = %v, failures = %v", durations, failures)
	}
}

func TestPostgresOperationMetrics(t *testing.T) {
	reader := testMetrics(t)
	repo, pool := testRepository(t)
	o := testOrder(t)
	if err := repo.Ping(t.Context()); err != nil {
		t.Fatalf("Ping error = %v", err)
	}
	if _, err := repo.Get(t.Context(), uuid.New()); !errors.Is(err, order.ErrOrderNotFound) {
		t.Fatalf("missing Get error = %v", err)
	}
	if err := repo.Save(t.Context(), o); err != nil {
		t.Fatalf("Save error = %v", err)
	}
	if _, err := repo.Get(t.Context(), o.OrderID); err != nil {
		t.Fatalf("Get error = %v", err)
	}
	if err := repo.Save(t.Context(), o); !errors.Is(err, order.ErrOrderAlreadyExists) {
		t.Fatalf("duplicate Save error = %v", err)
	}
	pool.Close()
	if _, err := repo.Get(t.Context(), o.OrderID); err == nil {
		t.Fatal("Get on closed pool unexpectedly succeeded")
	}
	if err := repo.Ping(t.Context()); err == nil {
		t.Fatal("Ping on closed pool unexpectedly succeeded")
	}
	durations, failures := collectOperationMetrics(t, reader)
	for _, key := range []string{"ping/success", "get/not_found", "save/success", "get/success", "save/conflict", "get/error", "ping/error"} {
		if durations[key] != 1 {
			t.Errorf("duration count %s = %d, want 1", key, durations[key])
		}
	}
	if len(durations) != 7 || len(failures) != 3 || failures["save/conflict"] != 1 || failures["get/error"] != 1 || failures["ping/error"] != 1 {
		t.Errorf("durations = %v, failures = %v", durations, failures)
	}
}

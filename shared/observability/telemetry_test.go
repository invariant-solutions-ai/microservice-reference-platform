// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package observability

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"go.opentelemetry.io/otel"
	collectormetrics "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	"google.golang.org/protobuf/proto"
)

func TestSetupExportsMetricsAndTracesOnShutdown(t *testing.T) {
	var mu sync.Mutex
	received := map[string][][]byte{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read error", http.StatusBadRequest)
			return
		}
		mu.Lock()
		received[r.URL.Path] = append(received[r.URL.Path], body)
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", server.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", server.URL+"/v1/traces")
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT", server.URL+"/v1/metrics")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_HEADERS", "")
	t.Setenv("OTEL_EXPORTER_OTLP_METRICS_HEADERS", "")

	// Instruments are normally constructed before service.Run calls Setup.
	counter, err := otel.Meter("test-before-setup").Int64Counter("test.before_setup")
	if err != nil {
		t.Fatal(err)
	}
	previousMeter := otel.GetMeterProvider()
	previousTracer := otel.GetTracerProvider()
	previousPropagator := otel.GetTextMapPropagator()
	t.Cleanup(func() {
		otel.SetMeterProvider(previousMeter)
		otel.SetTracerProvider(previousTracer)
		otel.SetTextMapPropagator(previousPropagator)
	})
	shutdown, err := Setup(t.Context(), "test-service")
	if err != nil {
		t.Fatal(err)
	}
	counter.Add(t.Context(), 1)
	_, span := otel.Tracer("test").Start(t.Context(), "test-span")
	span.End()
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(received["/v1/traces"]) == 0 || len(received["/v1/metrics"]) == 0 {
		t.Fatalf("missing exports: %v", received)
	}
	foundMetric, foundService := false, false
	for _, payload := range received["/v1/metrics"] {
		var request collectormetrics.ExportMetricsServiceRequest
		if err := proto.Unmarshal(payload, &request); err != nil {
			t.Fatal(err)
		}
		for _, resource := range request.ResourceMetrics {
			for _, attr := range resource.Resource.Attributes {
				if attr.Key == "service.name" && attr.Value.GetStringValue() == "test-service" {
					foundService = true
				}
			}
			for _, scope := range resource.ScopeMetrics {
				for _, metric := range scope.Metrics {
					if metric.Name == "test.before_setup" && len(metric.GetSum().GetDataPoints()) == 1 && metric.GetSum().DataPoints[0].GetAsInt() == 1 {
						foundMetric = true
					}
				}
			}
		}
	}
	if !foundMetric || !foundService {
		t.Fatalf("exported metric found = %t, service resource found = %t", foundMetric, foundService)
	}
}

// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package routing

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestUpstreamFailureMetrics(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	previous := otel.GetMeterProvider()
	otel.SetMeterProvider(provider)
	t.Cleanup(func() {
		otel.SetMeterProvider(previous)
		_ = provider.Shutdown(context.Background())
	})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/server-error":
			w.WriteHeader(http.StatusServiceUnavailable)
		case "/client-error":
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	proxy := NewReverseProxy(target)
	for _, path := range []string{"/success", "/client-error", "/server-error"} {
		proxy.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil))
	}
	upstream.Close()
	rec := httptest.NewRecorder()
	proxy.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/private-id", nil))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("transport failure status = %d", rec.Code)
	}

	var data metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int64{}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "edge.upstream.failures" {
				t.Fatalf("unexpected metric %q", m.Name)
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("unexpected data type %T", m.Data)
			}
			for _, point := range sum.DataPoints {
				attrs := point.Attributes.ToSlice()
				if len(attrs) != 1 || attrs[0].Key != "failure.type" {
					t.Fatalf("unexpected attributes %v", attrs)
				}
				counts[attrs[0].Value.AsString()] += point.Value
			}
		}
	}
	if len(counts) != 2 || counts["http_5xx"] != 1 || counts["transport"] != 1 {
		t.Fatalf("failure counts = %v", counts)
	}
}

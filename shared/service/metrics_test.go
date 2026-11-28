// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package service

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestHTTPMetricsBoundedAndCounted(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	previous := otel.GetMeterProvider()
	otel.SetMeterProvider(provider)
	t.Cleanup(func() {
		otel.SetMeterProvider(previous)
		_ = provider.Shutdown(context.Background())
	})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("POST /fail", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	mux.HandleFunc("GET /panic", func(http.ResponseWriter, *http.Request) { panic("test") })
	handler := newHTTPServer("test", ":0", mux).Handler

	for _, req := range []struct{ method, path string }{
		{"GET", "/orders/private-id-1"},
		{"GET", "/orders/private-id-2"},
		{"CUSTOM-PRIVATE-ID", "/unmatched/private-id"},
		{"POST", "/fail"},
		{"GET", "/panic"},
	} {
		func() {
			defer func() { _ = recover() }()
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(req.method, req.path, nil))
		}()
	}

	var data metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	counts := map[string]int64{}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			found[m.Name] = true
			switch values := m.Data.(type) {
			case metricdata.Sum[int64]:
				if m.Name != "http.server.request.count" {
					t.Fatalf("unexpected counter %q", m.Name)
				}
				var total int64
				for _, point := range values.DataPoints {
					total += point.Value
					checkHTTPAttributes(t, point.Attributes.ToSlice())
					method, _ := point.Attributes.Value("http.request.method")
					result, _ := point.Attributes.Value("result")
					status, ok := point.Attributes.Value("http.response.status_code")
					statusString := "none"
					if ok {
						statusString = fmt.Sprint(status.AsInt64())
					}
					route, _ := point.Attributes.Value("http.route")
					counts[method.AsString()+"/"+result.AsString()+"/"+statusString+"/"+route.AsString()] += point.Value
				}
				if total != 5 {
					t.Errorf("request count = %d, want 5", total)
				}
			case metricdata.Histogram[float64]:
				if m.Name != "http.server.request.duration" || m.Unit != "s" {
					t.Fatalf("unexpected histogram %q unit %q", m.Name, m.Unit)
				}
				var total uint64
				for _, point := range values.DataPoints {
					total += point.Count
					checkHTTPAttributes(t, point.Attributes.ToSlice())
					if point.Sum < 0 {
						t.Errorf("negative duration: %v", point.Sum)
					}
				}
				if total != 5 {
					t.Errorf("duration count = %d, want 5", total)
				}
			default:
				t.Fatalf("unexpected metric %q type %T", m.Name, m.Data)
			}
		}
	}
	if !found["http.server.request.count"] || !found["http.server.request.duration"] {
		t.Fatalf("missing HTTP metrics: %v", found)
	}
	for key, want := range map[string]int64{
		"GET/success/200/GET /orders/{id}": 2,
		"_OTHER/client_error/404/":         1,
		"POST/server_error/500/POST /fail": 1,
		"GET/aborted/none/GET /panic":      1,
	} {
		if counts[key] != want {
			t.Errorf("count %q = %d, want %d; all counts: %v", key, counts[key], want, counts)
		}
	}
}

func checkHTTPAttributes(t *testing.T, attrs []attribute.KeyValue) {
	t.Helper()
	for _, attr := range attrs {
		switch attr.Key {
		case "http.request.method", "http.response.status_code", "http.route", "result":
		default:
			t.Errorf("unexpected HTTP metric attribute: %s", attr.Key)
		}
	}
}

// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package cognito

import (
	"context"
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth"
	"go.opentelemetry.io/otel"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

func TestExchangeFailureMetrics(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	previous := otel.GetMeterProvider()
	otel.SetMeterProvider(provider)
	t.Cleanup(func() {
		otel.SetMeterProvider(previous)
		_ = provider.Shutdown(context.Background())
	})
	valid := &cognitoidentityprovider.GetDerivedTokenOutput{
		IssuedToken: aws.String("private-token"), IssuedTokenType: types.IssuedTokenTypeIdentifierTypeAccessToken,
		TokenType: types.OAuthTokenTypeTypeBearer, Scopes: []string{"orders/read"},
	}
	cases := []struct {
		subject string
		actor   fakeActor
		client  fakeExchangeAPI
		fail    bool
	}{
		{subject: "", actor: fakeActor{token: "actor"}, fail: true},
		{subject: "subject", actor: fakeActor{err: errors.New("private error")}, fail: true},
		{subject: "subject", actor: fakeActor{}, fail: true},
		{subject: "subject", actor: fakeActor{token: "actor"}, client: fakeExchangeAPI{err: errors.New("private error")}, fail: true},
		{subject: "subject", actor: fakeActor{token: "actor"}, fail: true},
		{subject: "subject", actor: fakeActor{token: "actor"}, client: fakeExchangeAPI{output: &cognitoidentityprovider.GetDerivedTokenOutput{IssuedToken: aws.String("token")}}, fail: true},
		{subject: "subject", actor: fakeActor{token: "actor"}, client: fakeExchangeAPI{output: valid}},
	}
	for _, tc := range cases {
		exchanger, err := NewTokenExchanger(&tc.client, tc.actor, "private-client", "private-secret", "orders", []string{"orders/read"})
		if err != nil {
			t.Fatal(err)
		}
		_, err = exchanger.Exchange(t.Context(), auth.TokenExchangeRequest{SubjectToken: tc.subject})
		if (err != nil) != tc.fail {
			t.Fatalf("Exchange error = %v, want failure %v", err, tc.fail)
		}
	}
	var data metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	var count int64
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name != "cognito.token_exchange.failures" {
				t.Fatalf("unexpected metric %q", m.Name)
			}
			sum, ok := m.Data.(metricdata.Sum[int64])
			if !ok {
				t.Fatalf("unexpected data type %T", m.Data)
			}
			for _, point := range sum.DataPoints {
				if point.Attributes.Len() != 0 {
					t.Fatalf("unexpected attributes %v", point.Attributes)
				}
				count += point.Value
			}
		}
	}
	if count != 6 {
		t.Fatalf("failure count = %d, want 6", count)
	}
}

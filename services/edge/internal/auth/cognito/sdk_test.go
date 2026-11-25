// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package cognito

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/auth"
)

func TestSDKActorTokenAndExchange(t *testing.T) {
	var actorCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode request: %v", err)
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		switch r.Header.Get("X-Amz-Target") {
		case "AWSCognitoIdentityProviderService.GetClientToken":
			actorCalls.Add(1)
			if body["ClientId"] != "actor-client" || body["Secret"] != "actor-secret" {
				t.Error("actor request credentials differ")
			}
			_, _ = w.Write([]byte(`{"ClientAuthenticationResult":{"AccessToken":"actor-token","ExpiresIn":3600,"TokenType":"Bearer"}}`))
		case "AWSCognitoIdentityProviderService.GetDerivedToken":
			if body["SubjectToken"] != "user-token" || body["ActorToken"] != "actor-token" ||
				body["ClientId"] != "exchange-client" || body["ClientSecret"] != "exchange-secret" ||
				body["SubjectTokenType"] != "ACCESS_TOKEN" || body["ActorTokenType"] != "ACCESS_TOKEN" ||
				body["RequestedTokenType"] != "ACCESS_TOKEN" {
				t.Error("exchange request fields differ")
			}
			_, _ = w.Write([]byte(`{"IssuedToken":"delegated-token","IssuedTokenType":"ACCESS_TOKEN","TokenType":"Bearer","Scopes":["orders/read"]}`))
		default:
			t.Errorf("unexpected operation %q", r.Header.Get("X-Amz-Target"))
			http.Error(w, "unknown operation", http.StatusBadRequest)
		}
	}))
	defer server.Close()

	client := cognitoidentityprovider.NewFromConfig(aws.Config{
		Region: "us-east-1", Credentials: aws.AnonymousCredentials{}, HTTPClient: server.Client(),
	}, func(o *cognitoidentityprovider.Options) { o.BaseEndpoint = aws.String(server.URL) })
	provider, err := NewTokenProvider(client, "actor-client", "actor-secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	exchanger, err := NewTokenExchanger(client, provider, "exchange-client", "exchange-secret", "orders", []string{"orders/read"})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		token, err := exchanger.Exchange(t.Context(), auth.TokenExchangeRequest{SubjectToken: "user-token"})
		if err != nil || token != "delegated-token" {
			t.Fatalf("Exchange() = %q, %v", token, err)
		}
	}
	if calls := actorCalls.Load(); calls != 1 {
		t.Errorf("actor token calls = %d, want 1", calls)
	}
}

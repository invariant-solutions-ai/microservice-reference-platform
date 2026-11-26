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
)

type fakeActor struct {
	token string
	err   error
}

func (f fakeActor) GetToken(context.Context) (string, error) { return f.token, f.err }

type fakeExchangeAPI struct {
	input  *cognitoidentityprovider.GetDerivedTokenInput
	output *cognitoidentityprovider.GetDerivedTokenOutput
	err    error
}

func (f *fakeExchangeAPI) GetDerivedToken(_ context.Context, input *cognitoidentityprovider.GetDerivedTokenInput, _ ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.GetDerivedTokenOutput, error) {
	f.input = input
	return f.output, f.err
}

func TestExchangeRequestsDelegatedAccessToken(t *testing.T) {
	client := &fakeExchangeAPI{output: &cognitoidentityprovider.GetDerivedTokenOutput{
		IssuedToken: aws.String("delegated"), IssuedTokenType: types.IssuedTokenTypeIdentifierTypeAccessToken,
		TokenType: types.OAuthTokenTypeTypeBearer, Scopes: []string{"orders/read"},
	}}
	exchanger, err := NewTokenExchanger(client, fakeActor{token: "actor"}, "client", "secret", "orders", []string{"orders/read"})
	if err != nil {
		t.Fatal(err)
	}
	token, err := exchanger.Exchange(t.Context(), auth.TokenExchangeRequest{SubjectToken: "user"})
	if err != nil || token != "delegated" {
		t.Fatalf("Exchange() = %q, %v", token, err)
	}
	in := client.input
	if aws.ToString(in.SubjectToken) != "user" || aws.ToString(in.ActorToken) != "actor" ||
		in.SubjectTokenType != types.TokenTypeIdentifierTypeAccessToken || in.ActorTokenType != types.TokenTypeIdentifierTypeAccessToken ||
		in.RequestedTokenType != types.IssuedTokenTypeIdentifierTypeAccessToken ||
		len(in.Audiences) != 1 || in.Audiences[0] != "orders" || len(in.Scopes) != 1 || in.Scopes[0] != "orders/read" {
		t.Fatalf("unexpected exchange input: %#v", in)
	}
}

func TestExchangeFailsClosed(t *testing.T) {
	for _, tt := range []struct {
		name   string
		actor  fakeActor
		output *cognitoidentityprovider.GetDerivedTokenOutput
	}{
		{name: "actor unavailable", actor: fakeActor{err: errors.New("offline")}},
		{name: "empty actor", actor: fakeActor{}},
		{name: "nil response", actor: fakeActor{token: "actor"}},
		{name: "missing token", actor: fakeActor{token: "actor"}, output: &cognitoidentityprovider.GetDerivedTokenOutput{}},
		{name: "wrong token type", actor: fakeActor{token: "actor"}, output: &cognitoidentityprovider.GetDerivedTokenOutput{IssuedToken: aws.String("token")}},
		{name: "unexpected scope", actor: fakeActor{token: "actor"}, output: &cognitoidentityprovider.GetDerivedTokenOutput{IssuedToken: aws.String("token"), IssuedTokenType: types.IssuedTokenTypeIdentifierTypeAccessToken, TokenType: types.OAuthTokenTypeTypeBearer, Scopes: []string{"orders/write"}}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			client := &fakeExchangeAPI{output: tt.output}
			exchanger, err := NewTokenExchanger(client, tt.actor, "client", "secret", "orders", []string{"orders/read"})
			if err != nil {
				t.Fatal(err)
			}

			if _, err := exchanger.Exchange(t.Context(), auth.TokenExchangeRequest{SubjectToken: "user"}); err == nil {
				t.Fatal("expected exchange failure")
			}
		})
	}
}

func TestExchangeAcceptsDownscopedToken(t *testing.T) {
	client := &fakeExchangeAPI{output: &cognitoidentityprovider.GetDerivedTokenOutput{
		IssuedToken: aws.String("delegated"), IssuedTokenType: types.IssuedTokenTypeIdentifierTypeAccessToken,
		TokenType: types.OAuthTokenTypeTypeBearer, Scopes: []string{"orders/read"},
	}}
	exchanger, err := NewTokenExchanger(client, fakeActor{token: "actor"}, "client", "secret", "orders", []string{"orders/read", "orders/write"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := exchanger.Exchange(t.Context(), auth.TokenExchangeRequest{SubjectToken: "user"}); err != nil {
		t.Fatalf("Exchange() rejected downscoped token: %v", err)
	}
}

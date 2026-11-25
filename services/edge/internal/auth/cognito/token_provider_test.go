// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package cognito

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
)

type fakeClientTokenAPI struct {
	calls  int
	output *cognitoidentityprovider.GetClientTokenOutput
	err    error
}

func (f *fakeClientTokenAPI) GetClientToken(_ context.Context, input *cognitoidentityprovider.GetClientTokenInput, _ ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.GetClientTokenOutput, error) {
	f.calls++
	if aws.ToString(input.ClientId) != "actor-id" || aws.ToString(input.Secret) != "actor-secret" {
		return nil, errors.New("incorrect actor credentials")
	}
	return f.output, f.err
}

func TestTokenProviderCachesAndRenews(t *testing.T) {
	client := &fakeClientTokenAPI{output: &cognitoidentityprovider.GetClientTokenOutput{ClientAuthenticationResult: &types.ClientAuthenticationResultType{AccessToken: aws.String("actor-token"), ExpiresIn: 100}}}
	provider, err := NewTokenProvider(client, "actor-id", "actor-secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	provider.now = func() time.Time { return now }

	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if token, err := provider.GetToken(t.Context()); err != nil || token != "actor-token" {
				t.Errorf("GetToken() = %q, %v", token, err)
			}
		}()
	}
	wg.Wait()
	if client.calls != 1 {
		t.Fatalf("calls = %d, want 1", client.calls)
	}
	now = now.Add(75 * time.Second)
	if _, err := provider.GetToken(t.Context()); err != nil || client.calls != 2 {
		t.Fatalf("refresh: calls = %d, error = %v", client.calls, err)
	}
}

func TestTokenProviderRejectsInvalidResponses(t *testing.T) {
	for _, output := range []*cognitoidentityprovider.GetClientTokenOutput{
		nil,
		{},
		{ClientAuthenticationResult: &types.ClientAuthenticationResultType{ExpiresIn: 60}},
		{ClientAuthenticationResult: &types.ClientAuthenticationResultType{AccessToken: aws.String("token")}},
	} {
		client := &fakeClientTokenAPI{output: output}
		provider, err := NewTokenProvider(client, "actor-id", "actor-secret", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := provider.GetToken(t.Context()); err == nil {
			t.Fatalf("expected error for %#v", output)
		}
	}
}

type blockingClientTokenAPI struct {
	started chan struct{}
	release chan struct{}
}

func (f *blockingClientTokenAPI) GetClientToken(ctx context.Context, _ *cognitoidentityprovider.GetClientTokenInput, _ ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.GetClientTokenOutput, error) {
	close(f.started)
	select {
	case <-f.release:
		return &cognitoidentityprovider.GetClientTokenOutput{ClientAuthenticationResult: &types.ClientAuthenticationResultType{AccessToken: aws.String("actor"), ExpiresIn: 100}}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func TestTokenProviderWaitingCallerCanCancel(t *testing.T) {
	client := &blockingClientTokenAPI{started: make(chan struct{}), release: make(chan struct{})}
	provider, err := NewTokenProvider(client, "actor-id", "actor-secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := provider.GetToken(t.Context())
		done <- err
	}()
	<-client.started
	ctx, cancel := context.WithCancel(t.Context())
	waiter := make(chan error, 1)
	go func() {
		_, err := provider.GetToken(ctx)
		waiter <- err
	}()
	cancel()
	select {
	case err := <-waiter:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("GetToken() error = %v, want context.Canceled", err)
		}
	case <-time.After(time.Second):
		t.Error("waiting GetToken did not return after cancellation")
	}
	close(client.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestTokenProviderRejectsTokenExpiredDuringAcquisition(t *testing.T) {
	client := &fakeClientTokenAPI{output: &cognitoidentityprovider.GetClientTokenOutput{
		ClientAuthenticationResult: &types.ClientAuthenticationResultType{AccessToken: aws.String("actor"), ExpiresIn: 1},
	}}
	provider, err := NewTokenProvider(client, "actor-id", "actor-secret", nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	calls := 0
	provider.now = func() time.Time {
		calls++
		if calls == 1 {
			return start
		}
		return start.Add(time.Second)
	}
	if _, err := provider.GetToken(t.Context()); !errors.Is(err, ErrTokenLifetimeInvalid) {
		t.Fatalf("GetToken() error = %v, want invalid lifetime", err)
	}
}

// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package cognito

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/auth"
)

const refreshLifetimeRatio = 0.75

var (
	ErrAccessTokenMissing   = errors.New("Cognito returned an empty access token")
	ErrTokenLifetimeInvalid = errors.New("Cognito returned an invalid token lifetime")
)

type clientTokenAPI interface {
	GetClientToken(context.Context, *cognitoidentityprovider.GetClientTokenInput, ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.GetClientTokenOutput, error)
}

type TokenProvider struct {
	client       clientTokenAPI
	clientID     string
	clientSecret string
	scopes       []string
	lock         chan struct{}
	accessToken  string
	refreshAt    time.Time
	now          func() time.Time
}

var _ auth.TokenProvider = (*TokenProvider)(nil)

func NewTokenProvider(client clientTokenAPI, clientID, clientSecret string, scopes []string) (*TokenProvider, error) {
	if client == nil || strings.TrimSpace(clientID) == "" || clientSecret == "" {
		return nil, errors.New("Cognito client, actor client ID and secret are required")
	}
	return &TokenProvider{client: client, clientID: strings.TrimSpace(clientID), clientSecret: clientSecret, scopes: append([]string(nil), scopes...), lock: make(chan struct{}, 1), now: time.Now}, nil
}

func (p *TokenProvider) GetToken(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	select {
	case p.lock <- struct{}{}:
		defer func() { <-p.lock }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	now := p.now()
	if p.accessToken != "" && now.Before(p.refreshAt) {
		return p.accessToken, nil
	}
	out, err := p.client.GetClientToken(ctx, &cognitoidentityprovider.GetClientTokenInput{
		ClientId: aws.String(p.clientID), Secret: aws.String(p.clientSecret), Scopes: p.scopes,
	})
	if err != nil {
		return "", fmt.Errorf("acquire Cognito actor token: %w", err)
	}
	if out == nil || out.ClientAuthenticationResult == nil || strings.TrimSpace(aws.ToString(out.ClientAuthenticationResult.AccessToken)) == "" {
		return "", ErrAccessTokenMissing
	}
	result := out.ClientAuthenticationResult
	if result.ExpiresIn <= 0 {
		return "", fmt.Errorf("%w: %d", ErrTokenLifetimeInvalid, result.ExpiresIn)
	}
	if !p.now().Before(now.Add(time.Duration(result.ExpiresIn) * time.Second)) {
		return "", fmt.Errorf("%w: token expired while being acquired", ErrTokenLifetimeInvalid)
	}
	p.accessToken = aws.ToString(result.AccessToken)
	p.refreshAt = now.Add(time.Duration(float64(time.Duration(result.ExpiresIn)*time.Second) * refreshLifetimeRatio))
	return p.accessToken, nil
}

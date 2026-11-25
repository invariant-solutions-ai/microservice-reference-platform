// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package cognito

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider"
	"github.com/aws/aws-sdk-go-v2/service/cognitoidentityprovider/types"
	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/auth"
)

var (
	ErrSubjectTokenRequired  = errors.New("subject access token is required")
	ErrActorTokenRequired    = errors.New("actor access token is required")
	ErrDelegatedTokenMissing = errors.New("token exchange returned no access token")
)

type derivedTokenAPI interface {
	GetDerivedToken(context.Context, *cognitoidentityprovider.GetDerivedTokenInput, ...func(*cognitoidentityprovider.Options)) (*cognitoidentityprovider.GetDerivedTokenOutput, error)
}

type TokenExchanger struct {
	client       derivedTokenAPI
	actor        auth.TokenProvider
	clientID     string
	clientSecret string
	audience     string
	scopes       []string
}

var _ auth.TokenExchanger = (*TokenExchanger)(nil)

func NewTokenExchanger(client derivedTokenAPI, actor auth.TokenProvider, clientID, clientSecret, audience string, scopes []string) (*TokenExchanger, error) {
	clientID = strings.TrimSpace(clientID)
	audience = strings.TrimSpace(audience)
	if client == nil || actor == nil || clientID == "" || clientSecret == "" || audience == "" {
		return nil, errors.New("Cognito client, actor provider, client ID, secret and audience are required")
	}
	normalized := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		if scope = strings.TrimSpace(scope); scope != "" {
			normalized = append(normalized, scope)
		}
	}
	if len(normalized) == 0 {
		return nil, errors.New("at least one Orders delegated scope is required")
	}
	return &TokenExchanger{client: client, actor: actor, clientID: clientID, clientSecret: clientSecret, audience: audience, scopes: normalized}, nil
}

func (e *TokenExchanger) Exchange(ctx context.Context, request auth.TokenExchangeRequest) (string, error) {
	subject := strings.TrimSpace(request.SubjectToken)
	if subject == "" {
		return "", ErrSubjectTokenRequired
	}
	actor, err := e.actor.GetToken(ctx)
	if err != nil {
		return "", fmt.Errorf("acquire actor token: %w", err)
	}
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return "", ErrActorTokenRequired
	}
	result, err := e.client.GetDerivedToken(ctx, &cognitoidentityprovider.GetDerivedTokenInput{
		SubjectToken:       aws.String(subject),
		SubjectTokenType:   types.TokenTypeIdentifierTypeAccessToken,
		ActorToken:         aws.String(actor),
		ActorTokenType:     types.TokenTypeIdentifierTypeAccessToken,
		RequestedTokenType: types.IssuedTokenTypeIdentifierTypeAccessToken,
		Audiences:          []string{e.audience},
		Scopes:             e.scopes,
		ClientId:           aws.String(e.clientID),
		ClientSecret:       aws.String(e.clientSecret),
	})
	if err != nil {
		return "", fmt.Errorf("acquire Orders token on behalf of caller: %w", err)
	}
	if result == nil || strings.TrimSpace(aws.ToString(result.IssuedToken)) == "" {
		return "", ErrDelegatedTokenMissing
	}
	if result.IssuedTokenType != types.IssuedTokenTypeIdentifierTypeAccessToken || result.TokenType != types.OAuthTokenTypeTypeBearer {
		return "", errors.New("token exchange returned a non-bearer access token")
	}
	granted := make(map[string]bool, len(result.Scopes))
	for _, scope := range result.Scopes {
		granted[scope] = true
	}
	for _, scope := range e.scopes {
		if !granted[scope] {
			return "", fmt.Errorf("token exchange did not grant required scope %q", scope)
		}
	}
	return aws.ToString(result.IssuedToken), nil
}

// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"
	"fmt"

	"github.com/coreos/go-oidc/v3/oidc"
)

type Identity struct {
	Subject string
}

type Authenticator struct {
	verifier         *oidc.IDTokenVerifier
	expectedAudience string
}

func NewAuthenticator(
	ctx context.Context,
	issuer string,
	clientID string,
	expectedAudience string,
) (*Authenticator, error) {
	provider, err := oidc.NewProvider(
		ctx,
		issuer,
	)
	if err != nil {
		return nil, fmt.Errorf("discover OIDC provider: %w", err)
	}
	verifier := provider.Verifier(
		&oidc.Config{
			ClientID: clientID,
		},
	)

	return &Authenticator{
		verifier:         verifier,
		expectedAudience: expectedAudience,
	}, nil
}

func (a *Authenticator) Authenticate(context context.Context, token string) (*Identity, error) {
	idToken, err := a.verifier.Verify(context, token)
	if err != nil {
		return nil, err
	}
	if a.expectedAudience != "" {
		found := false
		for _, audience := range idToken.Audience {
			if audience == a.expectedAudience {
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("ID token does not include expected audience %q", a.expectedAudience)
		}
	}

	var claims Claims
	if err := idToken.Claims(&claims); err != nil {
		return nil, err
	}

	return &Identity{Subject: claims.Subject}, nil
}

// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"

	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/identity"
)

type Authenticator interface {
	Authenticate(
		context context.Context,
		rawToken string,
	) (*identity.Identity, error)
}

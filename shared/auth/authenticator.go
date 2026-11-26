// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"
)

type Authenticator interface {
	Authenticate(
		context context.Context,
		rawToken string,
	) (*Identity, error)
}

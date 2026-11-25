// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package auth

import (
	"context"
)

type TokenExchangeRequest struct {
	SubjectToken string
}

type TokenExchanger interface {
	Exchange(
		ctx context.Context,
		request TokenExchangeRequest,
	) (string, error)
}

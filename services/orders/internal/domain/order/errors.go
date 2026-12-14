// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package order

import "errors"

// domain errors
var (
	ErrOwnerRequired      = errors.New("order owner is required")
	ErrCustomerIDRequired = errors.New("customer ID is required")
	ErrItemsRequired      = errors.New("order must contain at least one item")
	ErrTooManyItems       = errors.New("order must contain at most 100 items")
	ErrProductIDRequired  = errors.New("product ID is required")
	ErrInvalidQuantity    = errors.New("item quantity must be between 1 and 1000")
	ErrInvalidOrderID     = errors.New("invalid order ID")
)

// repository errors
var (
	ErrOrderAlreadyExists = errors.New("order already exists")
	ErrOrderNotFound      = errors.New("order not found")
)

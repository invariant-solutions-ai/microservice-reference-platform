// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package identity

type Identity struct {
	Subject string
	Scopes  []string
	Roles   []string
	//add TenantID if multi-tenancy is supported
}

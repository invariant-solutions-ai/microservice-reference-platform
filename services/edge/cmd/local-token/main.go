// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/invariant-solutions-ai/microservice-reference-platform/services/edge/internal/localauth"
	"github.com/invariant-solutions-ai/microservice-reference-platform/shared/auth/fake"
)

func main() {
	scopes := flag.String("scope", "orders/read orders/write", "space-separated scopes for the local test token")
	subject := flag.String("subject", localauth.ClientID, "subject (user) for the local test token")
	flag.Parse()
	path, err := localauth.KeyPath()
	if err != nil {
		fatal(err)
	}
	key, err := localauth.LoadKey(path)
	if err != nil {
		fatal(fmt.Errorf("start Edge in local mode first: %w", err))
	}
	provider, err := fake.NewTokenProviderWithKey(localauth.ClientID, strings.Fields(*scopes), key)
	if err != nil {
		fatal(err)
	}
	provider, err = provider.ForSubject(*subject)
	if err != nil {
		fatal(err)
	}
	token, err := provider.GetToken(context.Background())
	if err != nil {
		fatal(err)
	}
	fmt.Println(token)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}

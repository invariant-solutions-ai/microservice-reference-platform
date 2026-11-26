// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

// Package localauth manages the local-only client signing key.
package localauth

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const ClientID = "local-test-client"

func KeyPath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "microservice-reference-platform", "local-client-key.pem"), nil
}

func LoadKey(path string) (*rsa.PrivateKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read local client key: %w", err)
	}
	block, rest := pem.Decode(data)
	if block == nil || block.Type != "RSA PRIVATE KEY" || len(rest) != 0 {
		return nil, errors.New("invalid local client key PEM")
	}
	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse local client key: %w", err)
	}
	if err := key.Validate(); err != nil {
		return nil, fmt.Errorf("invalid local client key: %w", err)
	}
	return key, nil
}

func LoadOrCreateKey(path string) (*rsa.PrivateKey, error) {
	key, err := LoadKey(path)
	if err == nil || !errors.Is(err, fs.ErrNotExist) {
		return key, err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create local key directory: %w", err)
	}
	key, err = rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, fmt.Errorf("generate local client key: %w", err)
	}
	file, err := os.CreateTemp(dir, ".local-client-key-*")
	if err != nil {
		return nil, fmt.Errorf("create temporary local key: %w", err)
	}
	defer os.Remove(file.Name())
	if err := pem.Encode(file, &pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)}); err != nil {
		file.Close()
		return nil, fmt.Errorf("write local client key: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("close local client key: %w", err)
	}
	if err := os.Link(file.Name(), path); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return LoadKey(path)
		}
		return nil, fmt.Errorf("install local client key: %w", err)
	}
	return key, nil
}

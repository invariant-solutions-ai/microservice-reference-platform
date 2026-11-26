// Copyright 2026 Invariant Solutions LLC
// SPDX-License-Identifier: Apache-2.0

package localauth

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestLoadOrCreateKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local", "key.pem")
	if _, err := LoadKey(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("LoadKey() error = %v, want not exist", err)
	}

	const count = 3
	keys := make(chan string, count)
	errs := make(chan error, count)
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			key, err := LoadOrCreateKey(path)
			if err != nil {
				errs <- err
				return
			}
			keys <- key.N.String()
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	close(keys)
	expected := ""
	for key := range keys {
		if expected != "" && key != expected {
			t.Fatal("concurrent callers received different keys")
		}
		expected = key
	}
	loaded, err := LoadKey(path)
	if err != nil || loaded.N.String() != expected {
		t.Fatalf("LoadKey() did not return the persisted key: %v", err)
	}
}

func TestLoadKeyRejectsInvalidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "key.pem")
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreateKey(path); err == nil {
		t.Fatal("invalid key file was accepted")
	}
}

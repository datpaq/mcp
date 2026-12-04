// Copyright 2026 datpaq. Licensed under Apache-2.0. See LICENSE.

package store

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// captureStderr returns what fn writes to os.Stderr.
func captureStderr(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	old := os.Stderr
	os.Stderr = w
	fn()
	_ = w.Close()
	os.Stderr = old
	out, _ := io.ReadAll(r)
	return string(out)
}

// SetQuiet must silence UpsertBatch warnings (write-through cache) while a
// default store keeps them (datpaq sync).
func TestUpsertBatchQuietScopesWarnings(t *testing.T) {
	items := []json.RawMessage{json.RawMessage(`{"benchmarks":["sofr"]}`)} // no extractable ID
	for _, quiet := range []bool{false, true} {
		s, err := Open(filepath.Join(t.TempDir(), "data.db"))
		if err != nil {
			t.Fatalf("Open: %v", err)
		}
		s.SetQuiet(quiet)
		stderr := captureStderr(t, func() { _, _, _ = s.UpsertBatch("widgets", items) })
		_ = s.Close()
		warned := strings.Contains(stderr, "items skipped")
		if warned == quiet {
			t.Errorf("quiet=%v: warned=%v, stderr=%q", quiet, warned, stderr)
		}
	}
}

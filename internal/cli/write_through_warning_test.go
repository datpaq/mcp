// Copyright 2026 datpaq. Licensed under Apache-2.0. See LICENSE.

package cli

import "testing"

// Write-through caching is best-effort; an envelope with no extractable ID
// must not leak a store "items skipped" warning into machine output.
func TestDeclaredAPIAgentOutputHasNoCacheWarning(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	stdout, stderr, _, err := runAPICommand(t,
		`{"benchmarks":["sofr","libor"],"tenors":["1m","3m"]}`,
		"libor", "catalog", "--agent",
	)
	if err != nil {
		t.Fatalf("command failed: %v\nstderr: %s", err, stderr)
	}
	assertJSONOnly(t, stdout)
	assertNoWarning(t, stderr)
}

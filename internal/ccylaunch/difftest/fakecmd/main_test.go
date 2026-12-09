package main

import (
	"strings"
	"testing"
)

// Started outside a difftest sandbox, under a name that is no fake's, the helper refuses with the
// usage status and says what it was started as.
func TestStartedUnderNoFakesNameIsRefused(t *testing.T) {
	var stderr strings.Builder

	if got := run(&stderr); got != usageExit {
		t.Fatalf("exit %d, want %d", got, usageExit)
	}

	if !strings.Contains(stderr.String(), "no fake or front") {
		t.Errorf("the refusal does not say why: %q", stderr.String())
	}
}

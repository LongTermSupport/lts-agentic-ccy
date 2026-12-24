package main

import (
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func TestRunRefusesWrongArgumentsAndAFailedVerification(t *testing.T) {
	if err := run(t.Context(), &execx.Fake{}, nil); err == nil {
		t.Fatal("no arguments were accepted")
	}
	// A Fake with no script refuses the first git call.
	if err := run(t.Context(), &execx.Fake{}, []string{".", "v1.0.0", "abc", "signers"}); err == nil {
		t.Fatal("a tag that was never fetched passed")
	}
}

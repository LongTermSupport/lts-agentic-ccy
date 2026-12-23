package main

import (
	"bytes"
	"context"
	"testing"
)

func TestRunRefusesAnUnknownFlagBeforeTouchingAnything(t *testing.T) {
	var out, errOut bytes.Buffer

	if code := run(context.Background(), []string{"--nope"}, &out, &errOut); code != 64 {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
}

func TestRunPrintsHelp(t *testing.T) {
	var out, errOut bytes.Buffer

	if code := run(context.Background(), []string{"-h"}, &out, &errOut); code != 64 && code != 0 {
		t.Fatalf("exit %d", code)
	}

	if errOut.Len() == 0 {
		t.Fatal("help printed nothing")
	}
}

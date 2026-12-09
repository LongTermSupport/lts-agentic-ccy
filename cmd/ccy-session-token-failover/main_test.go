package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

func TestRunPrintsHelp(t *testing.T) {
	var out, errOut bytes.Buffer

	if code := run([]string{"--help"}, strings.NewReader(""), &out, &errOut); code != 0 || !strings.Contains(out.String(), "SYNOPSIS") {
		t.Fatalf("exit %d, out %q, err %q", code, out.String(), errOut.String())
	}
}

func TestRunRefusesAnUnknownArgument(t *testing.T) {
	var out, errOut bytes.Buffer

	if code := run([]string{"--nope"}, strings.NewReader(""), &out, &errOut); code != 64 {
		t.Fatalf("exit %d, want 64", code)
	}
}

func TestSleepStopsWhenTheContextEnds(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := sleep(ctx, time.Hour); err == nil {
		t.Fatal("a cancelled sleep reported success")
	}

	if err := sleep(context.Background(), time.Millisecond); err != nil {
		t.Fatal(err)
	}
}

func TestChanceStaysBelowItsLimit(t *testing.T) {
	for range 100 {
		got, err := chance(5)
		if err != nil || got < 0 || got >= 5 {
			t.Fatalf("chance(5) = %d", got)
		}
	}
}

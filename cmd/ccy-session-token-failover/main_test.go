package main

import (
	"bytes"
	"context"
	"errors"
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

func TestStartAnswersTheVersionQuestionWithoutRunningTheFailover(t *testing.T) {
	var out, errOut bytes.Buffer

	if code := start([]string{"--version"}, strings.NewReader(""), &out, &errOut); code != 0 || out.Len() == 0 {
		t.Fatalf("exit %d, out %q, err %q", code, out.String(), errOut.String())
	}

	if strings.Contains(out.String(), "SYNOPSIS") {
		t.Fatalf("the version question ran the command: %q", out.String())
	}
}

func TestStartRunsTheFailoverForAnyOtherArgument(t *testing.T) {
	var out, errOut bytes.Buffer

	if code := start([]string{"--help"}, strings.NewReader(""), &out, &errOut); code != 0 || !strings.Contains(out.String(), "SYNOPSIS") {
		t.Fatalf("exit %d, out %q, err %q", code, out.String(), errOut.String())
	}
}

type brokenSource struct{}

func (brokenSource) Read([]byte) (int, error) { return 0, errors.New("no entropy") }

func TestChanceSaysWhenTheRandomSourceFails(t *testing.T) {
	got, err := chanceFrom(brokenSource{}, 5)
	if err == nil || !strings.Contains(err.Error(), "no random number") || got != 0 {
		t.Fatalf("got %d, %v", got, err)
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

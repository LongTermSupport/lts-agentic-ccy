package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

var good = []string{
	"--tool", "ccy-sessions", "--version", "0.1.20",
	"--summary", "restore --check names no reason",
	"--happened", "it printed SKIPPED and stopped", "--expected", "a reason after SKIPPED",
	"--steps", "run restore --check", "--exit", "1",
}

type result struct {
	code   term.ExitCode
	stdout string
	stderr string
}

func runWith(args ...string) result {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return result{code: code, stdout: out.String(), stderr: errOut.String()}
}

func TestTheBodyIsPrintedFromTheFields(t *testing.T) {
	got := runWith(good...)
	if got.code != term.ExitOK || got.stderr != "" {
		t.Fatalf("exit %d, stderr %q", got.code, got.stderr)
	}
	for _, want := range []string{"ccy-sessions 0.1.20", "it printed SKIPPED and stopped", "exit status: 1"} {
		if !strings.Contains(got.stdout, want) {
			t.Fatalf("no %q in %q", want, got.stdout)
		}
	}
}

func TestTitleAndRepositoryAreWhatTheFilingNeeds(t *testing.T) {
	title := runWith(append([]string{"--title"}, good...)...)
	if title.code != term.ExitOK || title.stdout != "ccy-sessions: restore --check names no reason\n" {
		t.Fatalf("title: exit %d, %q", title.code, title.stdout)
	}
	repo := runWith("--repository", "--tool", "teamchat")
	if repo.code != term.ExitOK || repo.stdout != "LongTermSupport/lts-agentic-teamchat\n" {
		t.Fatalf("repository: exit %d, %q", repo.code, repo.stdout)
	}
}

// A refused field exits 65, names the field and the class on stderr and prints nothing on stdout.
func TestARefusedFieldPrintsNothingAndNamesTheClass(t *testing.T) {
	args := append(append([]string{}, good...), "--happened", "it read /home/alex/x/ccy.env")
	got := runWith(args...)
	if got.code != 65 || got.stdout != "" {
		t.Fatalf("exit %d, stdout %q", got.code, got.stdout)
	}
	if !strings.Contains(got.stderr, "happened") || !strings.Contains(got.stderr, "a path in a home or checkout directory") || strings.Contains(got.stderr, "alex") {
		t.Fatalf("stderr %q", got.stderr)
	}
}

func TestAnUnknownFlagOrAMissingValueIsUsage(t *testing.T) {
	for _, args := range [][]string{{"--nope"}, {"--tool"}, {}, {"--repository"}} {
		got := runWith(args...)
		if got.code != term.ExitUsage || got.stdout != "" || !strings.Contains(got.stderr, "usage:") {
			t.Fatalf("%v: exit %d, stdout %q, stderr %q", args, got.code, got.stdout, got.stderr)
		}
	}
}

func TestHelpIsPrintedAndSucceeds(t *testing.T) {
	for _, flag := range []string{"-h", "--help"} {
		got := runWith(flag)
		if got.code != term.ExitOK || !strings.Contains(got.stdout, "usage:") || !strings.Contains(got.stdout, "--happened") {
			t.Fatalf("%s: exit %d, %q", flag, got.code, got.stdout)
		}
	}
}

package tokenfailover

import (
	"context"
	"errors"
	"strings"
	"testing"
)

var errBroken = errors.New("the stream is broken")

// brokenStream fails every read and write.
type brokenStream struct{}

func (brokenStream) Read([]byte) (int, error)  { return 0, errBroken }
func (brokenStream) Write([]byte) (int, error) { return 0, errBroken }

func noSettings(string) (string, bool) { return "", false }

// A command whose own output cannot be written did not do what was asked, even when its work went
// well: it exits as an environment failure, never as success.
func TestACommandWhoseOutputCannotBeWrittenIsAnEnvironmentFailure(t *testing.T) {
	var errOut strings.Builder

	deps := Deps{Lookup: noSettings, Stdin: strings.NewReader(""), Stdout: brokenStream{}, Stderr: &errOut}

	if code := Main(context.Background(), deps, []string{"--help"}); code != exitEnvironment {
		t.Fatalf("exit %d, want %d", code, exitEnvironment)
	}
}

// Standard input that cannot be read is said, and is an environment failure.
func TestStandardInputThatCannotBeReadIsAnEnvironmentFailure(t *testing.T) {
	for _, flag := range []string{"--screen-state", "--usage-verdicts"} {
		var out, errOut strings.Builder

		deps := Deps{Lookup: noSettings, Stdin: brokenStream{}, Stdout: &out, Stderr: &errOut}

		if code := Main(context.Background(), deps, []string{flag}); code != exitEnvironment {
			t.Fatalf("%s: exit %d, want %d", flag, code, exitEnvironment)
		}

		if !strings.Contains(errOut.String(), "reading standard input") {
			t.Fatalf("%s: stderr %q does not say why", flag, errOut.String())
		}
	}
}

// A timeout setting that is not a whole number is refused with the setting named.
func TestASecondsSettingThatIsNotANumberIsRefused(t *testing.T) {
	var out, errOut strings.Builder

	lookup := func(key string) (string, bool) {
		if key == "CCY_TOKEN_FAILOVER_COMPACT_WAIT" {
			return "soon", true
		}

		return "", false
	}

	deps := Deps{Lookup: lookup, Stdin: strings.NewReader(""), Stdout: &out, Stderr: &errOut}

	if code := Main(context.Background(), deps, nil); code != exitEnvironment {
		t.Fatalf("exit %d, want %d", code, exitEnvironment)
	}

	if !strings.Contains(errOut.String(), "CCY_TOKEN_FAILOVER_COMPACT_WAIT") {
		t.Fatalf("stderr %q does not name the setting", errOut.String())
	}
}

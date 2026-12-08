package version_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/version"
)

func TestStringIsDevelopmentWhenNoReleaseIsLinkedIn(t *testing.T) {
	t.Parallel()

	if got := version.String(); got != "development" {
		t.Fatalf("String() = %q, want %q for a build with no release linked in", got, "development")
	}
}

func TestStringNamesTheReleaseOfAReleaseBuild(t *testing.T) {
	t.Parallel()

	if got := version.Of("v0.1.0"); got != "v0.1.0" {
		t.Fatalf("Of(%q) = %q, want the release itself", "v0.1.0", got)
	}

	if got := version.Of(""); got != "development" {
		t.Fatalf("Of(%q) = %q, want %q", "", got, "development")
	}
}

func TestAnswerPrintsTheVersionForTheVersionFlagAlone(t *testing.T) {
	t.Parallel()

	var out, errOut strings.Builder

	code, asked := version.Answer([]string{"--version"}, &out, &errOut)
	if code != 0 || !asked {
		t.Fatalf("Answer(--version) = %d, %v, want 0 and asked", code, asked)
	}

	if want := version.String() + "\n"; out.String() != want || errOut.Len() != 0 {
		t.Fatalf("Answer wrote %q and %q, want %q and nothing", out.String(), errOut.String(), want)
	}
}

func TestAnswerLeavesEveryOtherCommandLineAlone(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{nil, {}, {"--help"}, {"--version", "x"}, {"x", "--version"}, {"-version"}} {
		var out, errOut strings.Builder

		code, asked := version.Answer(args, &out, &errOut)
		if asked || code != 0 || out.Len() != 0 || errOut.Len() != 0 {
			t.Errorf("Answer(%q) = %d, %v with %q and %q, want no answer and no output", args, code, asked, out.String(), errOut.String())
		}
	}
}

type failingWriter struct{}

var errNoWrite = errors.New("no write")

func (failingWriter) Write([]byte) (int, error) { return 0, errNoWrite }

func TestAnswerSaysWhenTheVersionCannotBeWritten(t *testing.T) {
	t.Parallel()

	var errOut strings.Builder

	code, asked := version.Answer([]string{"--version"}, failingWriter{}, &errOut)
	if code != 1 || !asked || !strings.Contains(errOut.String(), errNoWrite.Error()) {
		t.Fatalf("Answer on a closed stdout = %d, %v with %q, want 1, asked and the cause on stderr", code, asked, errOut.String())
	}

	if code, asked := version.Answer([]string{"--version"}, failingWriter{}, failingWriter{}); code != 1 || !asked {
		t.Fatalf("Answer with no output at all = %d, %v, want 1 and asked", code, asked)
	}
}

func TestNumberOfAReleaseIsTheTagWithoutItsV(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"v0.1.1":      "0.1.1",
		"v10.20.30":   "10.20.30",
		"0.1.1":       "0.1.1",
		"":            "",
		"development": "",
		"v0.1.1-rc.1": "0.1.1-rc.1",
	}

	for linked, want := range cases {
		if got := version.NumberOf(linked); got != want {
			t.Errorf("version.NumberOf(%q) = %q, want %q", linked, got, want)
		}
	}
}

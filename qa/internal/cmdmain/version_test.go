package cmdmain

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

func TestVersionPrintsTheLinkedReleaseForTheVersionFlagAlone(t *testing.T) {
	var out bytes.Buffer

	answered, err := answerVersion([]string{"--version"}, &out, "v1.2.3")

	if !answered || err != nil || out.String() != "v1.2.3\n" {
		t.Fatalf("answered %v, err %v, out %q", answered, err, out.String())
	}
}

func TestAnUnlinkedBuildSaysItIsADevelopmentBuild(t *testing.T) {
	var out bytes.Buffer

	answered, err := answerVersion([]string{"--version"}, &out, "")

	if !answered || err != nil || out.String() != "development\n" {
		t.Fatalf("answered %v, err %v, out %q", answered, err, out.String())
	}
}

func TestAnythingElseIsNotAVersionRequestAndPrintsNothing(t *testing.T) {
	for _, args := range [][]string{nil, {}, {"--version", "x"}, {"x"}, {"--versions"}, {"-version"}} {
		var out bytes.Buffer

		answered, err := answerVersion(args, &out, "v1.2.3")

		if answered || err != nil || out.Len() != 0 {
			t.Errorf("args %q: answered %v, err %v, out %q", args, answered, err, out.String())
		}
	}
}

// failWriter is a stdout that cannot be written, as a closed pipe is.
type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }

func TestAVersionThatCannotBeWrittenIsAnErrorNotASilentSuccess(t *testing.T) {
	answered, err := answerVersion([]string{"--version"}, failWriter{}, "v1.2.3")

	if !answered || err == nil {
		t.Fatalf("answered %v, err %v: a version that never reached stdout must fail", answered, err)
	}
}

func TestTheHelperExitsZeroOnAnAnsweredVersionAndTheCommandsOwnCodeWhenItCannotBeWritten(t *testing.T) {
	var out, errOut bytes.Buffer

	code, answered := handleVersion([]string{"--version"}, &out, &errOut, 3, "v1.2.3")

	if !answered || code != 0 || out.String() != "v1.2.3\n" || errOut.Len() != 0 {
		t.Fatalf("code %d, answered %v, out %q, stderr %q", code, answered, out.String(), errOut.String())
	}

	errOut.Reset()
	code, answered = handleVersion([]string{"--version"}, failWriter{}, &errOut, 3, "v1.2.3")

	if !answered || code != 3 || !strings.Contains(errOut.String(), "ERROR: the version could not be written") {
		t.Fatalf("code %d, answered %v, stderr %q: a lost version must exit with the cannot-run code", code, answered, errOut.String())
	}

	code, answered = handleVersion([]string{"run"}, &out, &errOut, 3, "v1.2.3")

	if answered || code != 0 {
		t.Fatalf("code %d, answered %v: another argument is not a version request", code, answered)
	}
}

// The release builds every command under qa/cmd and its smoke job runs each with --version, so a
// command that does not answer it fails the release. This catches it at the gate instead.
func TestEveryQACommandAnswersTheVersionFlag(t *testing.T) {
	mains, err := filepath.Glob(filepath.Join(reporoot.Dir(t), "qa", "cmd", "*", "main.go"))
	if err != nil || len(mains) == 0 {
		t.Fatalf("no qa command found (%v): the path to qa/cmd is wrong", err)
	}

	for _, main := range mains {
		text, err := os.ReadFile(main)
		if err != nil {
			t.Fatal(err)
		}

		if !strings.Contains(string(text), "cmdmain.AnswersVersion(") {
			t.Errorf("%s does not answer --version through cmdmain.AnswersVersion", main)
		}
	}
}

package cctoken

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// recordRun is one `cc-token record` against a fake that stands in for ccy-sessions.
func (w *world) recordRun(fake *execx.Fake, args ...string) term.ExitCode {
	w.out.Reset()
	w.err.Reset()
	app := App{
		Stdout: &w.out, Stderr: &w.err, Runner: fake,
		Getenv: func(k string) string { return map[string]string{"HOME": w.home}[k] },
		Now:    func() time.Time { return time.Date(2030, 3, 4, 12, 0, 0, 0, time.UTC) },
	}
	return app.Run(append([]string{"record"}, args...))
}

// everything a run showed or sent: the child's name, words, environment and the run's output.
func everything(fake *execx.Fake, w *world) string {
	var b bytes.Buffer
	for _, c := range fake.Calls() {
		b.WriteString(strings.Join(append([]string{c.Name}, c.Args...), " ") + "\n")
		b.WriteString(strings.Join(c.Env, " ") + "\n")
	}
	return b.String() + w.out.String() + w.err.String()
}

// R1: the name of the file a person chose is handed to ccy-sessions record-token with the session's
// name, and nothing of the file's content: the canary file holds a value that must be found
// nowhere a run could show it (issue 225).
func TestRecordHandsOverTheFilesNameNeverItsValue(t *testing.T) {
	w := newWorld(t)
	canary := "sk-ant-oat01-CANARY" + strings.Repeat("z", 90)
	path := w.token("work.2031-01-01.token", canary)
	fake := &execx.Fake{}
	fake.On([]string{"ccy-sessions"}, execx.Result{})

	if code := w.recordRun(fake, "cc-proj", path); code != term.ExitOK {
		t.Fatalf("exit %d; stderr %q", code, w.err.String())
	}
	calls := fake.Calls()
	if len(calls) != 1 || calls[0].Name != "ccy-sessions" || strings.Join(calls[0].Args, " ") != "record-token cc-proj work" {
		t.Fatalf("calls %+v", calls)
	}
	if seen := everything(fake, w); strings.Contains(seen, "CANARY") || strings.Contains(seen, "oat01") {
		t.Fatalf("the token's value or its prefix reached a command or the output:\n%s", seen)
	}
}

// R2: a path that is no dated token file's, or whose name is no token's name, is refused and nothing runs.
func TestRecordRefusesAPathThatIsNoTokenFile(t *testing.T) {
	w := newWorld(t)
	for _, file := range []string{"work.txt", "work.token", ".2031-01-01.token", "sk-ant-oat01-xx.2031-01-01.token", "-x.2031-01-01.token"} {
		fake := &execx.Fake{}
		if code := w.recordRun(fake, "cc-proj", w.token(file, goodValue)); code == term.ExitOK || len(fake.Calls()) != 0 {
			t.Errorf("%s: exit %d, %d calls", file, code, len(fake.Calls()))
		}
		if seen := everything(fake, w); strings.Contains(seen, "oat01-xx") {
			t.Errorf("%s: a name that is a value is repeated:\n%s", file, seen)
		}
	}
}

// R3: a record-token that fails fails the run, with what it said and what that means: the seat
// would not start again by itself.
func TestRecordFailureIsSaidAndFails(t *testing.T) {
	w := newWorld(t)
	path := w.token("work.2031-01-01.token", goodValue)
	fake := &execx.Fake{}
	fake.On([]string{"ccy-sessions"}, execx.Result{Stderr: []byte("ERROR: cc-proj already names token other\n"), ExitCode: 1})
	if code := w.recordRun(fake, "cc-proj", path); code != term.ExitFailure {
		t.Fatalf("exit %d", code)
	}
	for _, want := range []string{"already names token other", "will not start again by itself"} {
		if !strings.Contains(w.err.String(), want) {
			t.Errorf("stderr lacks %q: %q", want, w.err.String())
		}
	}
}

// R4: what record-token says (its one line) is shown on stderr; stdout stays empty.
func TestRecordSaysWhatTheRecordNowHoldsOnStderr(t *testing.T) {
	w := newWorld(t)
	path := w.token("work.2031-01-01.token", goodValue)
	fake := &execx.Fake{}
	fake.On([]string{"ccy-sessions"}, execx.Result{Stdout: []byte("cc-proj TOKEN-RECORDED\n")})
	if code := w.recordRun(fake, "cc-proj", path); code != term.ExitOK || w.out.Len() != 0 {
		t.Fatalf("exit %d, stdout %q", code, w.out.String())
	}
	if !strings.Contains(w.err.String(), "cc-proj TOKEN-RECORDED") {
		t.Fatalf("stderr %q", w.err.String())
	}
}

// R5: record takes exactly a session and a file.
func TestRecordTakesASessionAndAFile(t *testing.T) {
	w := newWorld(t)
	fake := &execx.Fake{}
	for _, args := range [][]string{nil, {"cc-proj"}, {"cc-proj", "a", "b"}} {
		if code := w.recordRun(fake, args...); code != term.ExitUsage {
			t.Errorf("%q: exit %d, want 64", args, code)
		}
	}
	if len(fake.Calls()) != 0 {
		t.Fatalf("calls %+v", fake.Calls())
	}
}

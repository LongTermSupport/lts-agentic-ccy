package sessions

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccylaunch"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessclose"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// retokenHost is a host with the host cc session cc-proj recorded with args, restorable, and
// the restore wired.
func retokenHost(t *testing.T, args ...string) *harness {
	t.Helper()
	h := newHarness(t)
	restoreHost(h)
	restoreOn(h, true)
	h.clock = time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC)
	if !slices.Contains(args, "--teams") {
		args = append([]string{"--bus"}, args...)
	}
	dir := realDir(t, h, "c")
	// The session is listed once the restore has started it, as tmux would.
	started := false
	h.fake.OnFunc([]string{"systemd-run"}, func(execx.Cmd) (execx.Result, error) {
		started = true
		return execx.Result{}, nil
	})
	h.fake.OnFunc([]string{"tmux", "-L", "ccy", "list-sessions"}, func(execx.Cmd) (execx.Result, error) {
		if !started {
			return execx.Result{}, nil
		}
		return execx.Result{Stdout: []byte("cc-proj 0 " + dir + "\n")}, nil
	})
	record(t, h, registry.Record{Name: "cc-proj", Dir: dir, Launcher: "/launch/cc", Prefix: "cc", Restore: true, Args: args})
	h.out.Reset()
	h.errOut.Reset()
	return h
}

// A session that is not running is moved to the new token and model, and started on them: the
// record's other arguments stay as they were.
func TestRetokenMovesAStoppedSessionAndRestoresIt(t *testing.T) {
	h := retokenHost(t, "--teams", "1@alpha", "--token", "old", "--model", "opus")

	exitCodeIs(t, h.run("retoken", "cc-proj", "fresh", "--model", "sonnet"), 0, h)

	want := []string{"--teams", "1@alpha", "--token", "fresh", "--model", "sonnet"}
	if got := recordOf(t, h).Args; !slices.Equal(got, want) {
		t.Fatalf("args %q, want %q", got, want)
	}
	if n := len(startedSessions(h)); n != 1 {
		t.Fatalf("%d sessions were started, want 1; ran %q", n, h.ran())
	}
	if !strings.Contains(h.stdout(), "cc-proj RETOKENED old -> fresh") {
		t.Fatalf("stdout %q", h.stdout())
	}
}

// A record with no --token (or --model) gets one: ahead of the `--` that ends the launcher's own
// arguments, never after it.
func TestRetokenPutsANewFlagBeforeTheDoubleDash(t *testing.T) {
	cases := []struct{ in, want []string }{
		{[]string{"--bus", "--", "--token", "claude-arg"}, []string{"--bus", "--token", "fresh", "--", "--token", "claude-arg"}},
		{[]string{"--token", "old", "--bus"}, []string{"--token", "fresh", "--bus"}},
		{[]string{"--token", "a", "--token", "b"}, []string{"--token", "a", "--token", "fresh"}},
	}
	for _, c := range cases {
		got, err := withFlag(c.in, "--token", "fresh")
		if err != nil || !slices.Equal(got, c.want) {
			t.Fatalf("withFlag(%q) = %q, %v; want %q", c.in, got, err, c.want)
		}
	}
}

// A flag the record holds with no value is refused, not given the next option as its value.
func TestRetokenRefusesAValuelessFlag(t *testing.T) {
	for _, in := range [][]string{{"--token", "--bus"}, {"--bus", "--token"}} {
		if got, err := withFlag(in, "--token", "fresh"); err == nil {
			t.Fatalf("withFlag(%q) = %q, no error", in, got)
		}
	}
}

// A record marked no-restore is refused before the session is touched: the restore would skip it,
// so closing it would only end it.
func TestRetokenRefusesARecordMarkedNoRestore(t *testing.T) {
	h := retokenHost(t, "--token", "old")
	store, err := registry.Locate(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.SetRestore("cc-proj", false); err != nil {
		t.Fatal(err)
	}
	closer := &closingFake{answer: sessclose.Result{Outcome: sessclose.Exited}}
	h.app.Closer = closer
	h.sessions("cc-proj 0 " + realDir(t, h, "c"))

	exitCodeIs(t, h.run("retoken", "cc-proj", "fresh"), term.ExitFailure, h)

	if len(closer.asked) != 0 || !strings.Contains(h.stderr(), "no-restore") {
		t.Fatalf("closed %v; stderr %q", closer.asked, h.stderr())
	}
}

// A restore that starts nothing is not a retoken: the verb fails rather than say RETOKENED.
func TestRetokenFailsWhenNothingRunsAfterTheRestore(t *testing.T) {
	h := retokenHost(t, "--token", "old")
	h.fake.On([]string{"systemd-run"}, execx.Result{ExitCode: 1, Stderr: []byte("no")})

	exitCodeIs(t, h.run("retoken", "cc-proj", "fresh"), term.ExitFailure, h)

	if strings.Contains(h.stdout(), "RETOKENED") {
		t.Fatalf("stdout %q", h.stdout())
	}
}

// --dry-run says what would be done and does none of it: nothing is closed, written or started.
func TestRetokenDryRunChangesNothing(t *testing.T) {
	h := retokenHost(t, "--token", "old")
	closer := &closingFake{answer: sessclose.Result{Outcome: sessclose.Exited}}
	h.app.Closer = closer
	h.sessions("cc-proj 0 " + realDir(t, h, "c"))
	before := recordOf(t, h)

	exitCodeIs(t, h.run("retoken", "cc-proj", "fresh", "--model", "sonnet", "--dry-run"), 0, h)

	if !sameRecord(recordOf(t, h), before) || len(closer.asked) != 0 || len(startedSessions(h)) != 0 {
		t.Fatalf("a dry run changed something: record %+v, closed %v, started %v", recordOf(t, h), closer.asked, startedSessions(h))
	}
	for _, want := range []string{"dry run", "old -> fresh", "--model sonnet", "close"} {
		if !strings.Contains(h.stdout(), want) {
			t.Fatalf("stdout %q lacks %q", h.stdout(), want)
		}
	}
}

// A running session is closed without compacting first, its record is kept, and the restore
// that follows starts it on the new token.
func TestRetokenClosesARunningSessionWithoutCompacting(t *testing.T) {
	h := retokenHost(t, "--token", "old")
	closer := &closingFake{answer: sessclose.Result{Outcome: sessclose.Exited, Note: "record kept"}}
	h.app.Closer = closer
	h.sessions("cc-proj 0 " + realDir(t, h, "c"))

	exitCodeIs(t, h.run("retoken", "cc-proj", "fresh"), 0, h)

	if len(closer.asked) != 1 || closer.asked[0].Name != "cc-proj" || !closer.asked[0].NoCompact || closer.asked[0].Retire {
		t.Fatalf("closed %+v, want cc-proj without compacting and without retiring", closer.asked)
	}
	got, found := registry.RecordedToken(recordOf(t, h).Args)
	if !found || got != "fresh" {
		t.Fatalf("token %q (found %v)", got, found)
	}
}

// A close that did not end the session leaves everything as it was: the record is not changed
// and nothing is started on top of a running session.
func TestRetokenLeavesAllAloneWhenTheCloseFails(t *testing.T) {
	h := retokenHost(t, "--token", "old")
	h.app.Closer = &closingFake{answer: sessclose.Result{Outcome: sessclose.Failed, Note: "claude stayed busy"}}
	h.sessions("cc-proj 0 " + realDir(t, h, "c"))
	before := recordOf(t, h)

	exitCodeIs(t, h.run("retoken", "cc-proj", "fresh"), 1, h)

	if !sameRecord(recordOf(t, h), before) || len(startedSessions(h)) != 0 {
		t.Fatalf("changed after a failed close: %+v, started %v", recordOf(t, h), startedSessions(h))
	}
	if !strings.Contains(h.stderr(), "left as it was") {
		t.Fatalf("stderr %q", h.stderr())
	}
}

// A token the restore would refuse is refused before anything is closed or written, with the
// restore's own reason.
func TestRetokenRefusesATokenThatWouldNotStart(t *testing.T) {
	cases := map[string]func(*harness){
		"expired": func(h *harness) { h.tokens.expired = map[string]bool{"fresh": true} },
		"missing": func(h *harness) { h.tokens.missing = map[string]bool{"fresh": true} },
		"used up": func(h *harness) {
			h.tokens.usage = map[string]ccylaunch.Usability{"/tokens/fresh.2099-01-01.token": {State: ccylaunch.UsageUsedUp}}
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			h := retokenHost(t, "--token", "old")
			closer := &closingFake{answer: sessclose.Result{Outcome: sessclose.Exited}}
			h.app.Closer = closer
			h.sessions("cc-proj 0 " + realDir(t, h, "c"))
			setup(h)
			before := recordOf(t, h)

			exitCodeIs(t, h.run("retoken", "cc-proj", "fresh"), 1, h)

			if !sameRecord(recordOf(t, h), before) || len(closer.asked) != 0 {
				t.Fatalf("something was done for a refused token: closed %v", closer.asked)
			}
			if !strings.Contains(h.stderr(), "the restore would refuse") || !strings.Contains(h.stderr(), "fresh") {
				t.Fatalf("stderr %q does not give the restore's refusal for the token", h.stderr())
			}
		})
	}
}

// What is not a session, a record or a token's name is a usage mistake or a failure that says so,
// and a word that starts like a token's value is never repeated.
func TestRetokenRefusesBadInput(t *testing.T) {
	h := retokenHost(t, "--token", "old")
	cases := []struct {
		args []string
		want term.ExitCode
	}{
		{[]string{"retoken"}, term.ExitUsage},
		{[]string{"retoken", "cc-proj"}, term.ExitUsage},
		{[]string{"retoken", "not a name", "fresh"}, term.ExitUsage},
		{[]string{"retoken", "cc-proj", "a/b"}, term.ExitUsage},
		{[]string{"retoken", "cc-proj", "fresh", "--model"}, term.ExitUsage},
		{[]string{"retoken", "cc-proj", "fresh", "--wat"}, term.ExitUsage},
		{[]string{"retoken", "cc-other", "fresh"}, term.ExitFailure},
	}
	for _, c := range cases {
		h.out.Reset()
		h.errOut.Reset()
		exitCodeIs(t, h.run(c.args...), c.want, h)
	}
	h.errOut.Reset()
	exitCodeIs(t, h.run("retoken", "cc-proj", "sk-ant-"+"oat01-secretvalue"), term.ExitUsage, h)
	if strings.Contains(h.stderr(), "secretvalue") {
		t.Fatalf("a token's value was repeated: %q", h.stderr())
	}
}

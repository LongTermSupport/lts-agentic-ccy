package sessions

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
)

// declareCCProj stores the host cc session cc-proj's record with args as its arguments, written
// directly: declare would judge it for a restore first, which is not what these tests are about.
func declareCCProj(t *testing.T, h *harness, args ...string) {
	t.Helper()
	dir := declareHost(h)
	store, err := registry.Locate(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	rec := registry.Record{Name: "cc-proj", Dir: dir, Launcher: registry.CCLauncher, Prefix: prefixCC, Restore: true, Args: args}
	if err := store.Write(rec); err != nil {
		t.Fatal(err)
	}
	h.out.Reset()
	h.errOut.Reset()
}

// recordOf is the stored record of the session cc-proj.
func recordOf(t *testing.T, h *harness) registry.Record {
	t.Helper()
	store, err := registry.Locate(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := store.Get("cc-proj")
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

// The token a person chose at the chooser is put into the session's record, and nothing else
// about the record changes: a boot restore then starts cc with --token NAME and no chooser
// (issue 225).
func TestRecordTokenPutsTheChosenNameIntoTheRecord(t *testing.T) {
	h := newHarness(t)
	declareCCProj(t, h, "--teams", "1@alpha", "--model", "opus")
	before := recordOf(t, h)

	exitCodeIs(t, h.run("record-token", "cc-proj", "fine"), 0, h)
	if h.stdout() != "cc-proj TOKEN-RECORDED\n" {
		t.Fatalf("stdout %q; stderr %q", h.stdout(), h.stderr())
	}
	got := recordOf(t, h)
	want := []string{"--teams", "1@alpha", "--model", "opus", "--token", "fine"}
	if !slices.Equal(got.Args, want) {
		t.Fatalf("args %q, want %q", got.Args, want)
	}
	got.Args = before.Args
	if !sameRecord(got, before) {
		t.Fatalf("something besides the arguments changed:\n%+v\n%+v", got, before)
	}
}

// A record record-token wrote is one the restore judges as it judges a declared one: the seat
// starts on the recorded token with no chooser, so `restore --check` calls it restorable, and
// when the token has left the pool since, calls it UNRESTORABLE token-missing with the fix.
func TestARecordRecordTokenWroteIsJudgedByTheRestoreCheck(t *testing.T) {
	h := newHarness(t)
	restoreHost(h)
	restoreOn(h, true)
	h.clock = time.Date(2030, 3, 4, 9, 0, 0, 0, time.UTC)
	record(t, h, registry.Record{Name: "cc-proj", Dir: realDir(t, h, "c"), Launcher: "/launch/cc", Prefix: "cc", Restore: true, Args: []string{"--bus"}})
	exitCodeIs(t, h.run("record-token", "cc-proj", "fine"), 0, h)
	h.out.Reset()
	h.errOut.Reset()

	exitCodeIs(t, h.run("restore", "--check"), 0, h)
	if h.stdout() != "cc-proj RESTORABLE\n" {
		t.Fatalf("stdout %q; stderr %q", h.stdout(), h.stderr())
	}

	h.out.Reset()
	h.errOut.Reset()
	h.tokens.missing = map[string]bool{"fine": true}
	exitCodeIs(t, h.run("restore", "--check"), 1, h)
	if h.stdout() != "cc-proj UNRESTORABLE token-missing\n" {
		t.Fatalf("stdout %q; stderr %q", h.stdout(), h.stderr())
	}
	contains(t, "the fix", h.stderr(), "its --token fine names no token file in the pool", "Declare it with a token that exists")
}

// With no words of claude's the name goes last; the same name again is a no-op.
func TestRecordTokenAppendsAndIsIdempotent(t *testing.T) {
	h := newHarness(t)
	declareCCProj(t, h, "--teams", "1@alpha")
	exitCodeIs(t, h.run("record-token", "cc-proj", "fine"), 0, h)
	if got := recordOf(t, h).Args; !slices.Equal(got, []string{"--teams", "1@alpha", "--token", "fine"}) {
		t.Fatalf("args %q", got)
	}
	h.out.Reset()
	exitCodeIs(t, h.run("record-token", "cc-proj", "fine"), 0, h)
	if h.stdout() != "cc-proj TOKEN-UNCHANGED\n" {
		t.Fatalf("second run stdout %q", h.stdout())
	}
}

// A record that already holds a token name keeps it: what a declaration wrote is not replaced
// by a later choice, and a different name is refused so nobody takes it for done.
func TestRecordTokenNeverReplacesTheNameARecordHolds(t *testing.T) {
	h := newHarness(t)
	declareCCProj(t, h, "--token", "work")
	exitCodeIs(t, h.run("record-token", "cc-proj", "other"), 1, h)
	contains(t, "refusal", h.stderr(), "already names token work")
	if got := recordOf(t, h).Args; !slices.Equal(got, []string{"--token", "work"}) {
		t.Fatalf("args %q", got)
	}
}

// Only a host cc session takes a token name this way: a ccy record is refused, and nothing is
// written to it.
func TestRecordTokenRefusesACcyRecord(t *testing.T) {
	h := newHarness(t)
	dir := declareHost(h)
	store, err := registry.Locate(h.app.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Write(registry.Record{Name: "ccy-proj", Dir: dir, Launcher: launcher, Prefix: prefixCcy, Restore: true}); err != nil {
		t.Fatal(err)
	}
	before := recordBytes(t, h)
	exitCodeIs(t, h.run("record-token", "ccy-proj", "fine"), 1, h)
	contains(t, "refusal", h.stderr(), "not a host cc session")
	if recordBytes(t, h) != before {
		t.Fatal("the ccy record was written")
	}
}

// A session with no record (started with --no-restore, or not under ccy's tmux) has nothing to
// record into: that is said, and it is not a failure.
func TestRecordTokenWithNoRecordSaysSo(t *testing.T) {
	h := newHarness(t)
	declareHost(h)
	exitCodeIs(t, h.run("record-token", "cc-proj", "fine"), 0, h)
	if h.stdout() != "cc-proj NO-RECORD\n" {
		t.Fatalf("stdout %q; stderr %q", h.stdout(), h.stderr())
	}
}

// Only a name is taken: a word that is no token's name, or more than two words, is a usage
// mistake and nothing is written. A token's value has no way in.
func TestRecordTokenTakesOnlyANameFromWords(t *testing.T) {
	h := newHarness(t)
	declareCCProj(t, h)
	for _, args := range [][]string{
		{"record-token"},
		{"record-token", "cc-proj"},
		{"record-token", "cc-proj", "fine", "extra"},
		{"record-token", "cc-proj", "--model"},
		{"record-token", "cc-proj", "a b"},
		{"record-token", "cc-proj", "sk-ant-oat01-" + strings.Repeat("x", 80)},
		{"record-token", "cc-proj", strings.Repeat("q", 90)},
		{"record-token", "ccz-proj", "fine"},
	} {
		h.errOut.Reset()
		if code := h.run(args...); code != 64 {
			t.Fatalf("%q: exit %d, want 64; stderr %q", args, code, h.stderr())
		}
		if strings.Contains(h.stderr(), "xxxx") || strings.Contains(h.stderr(), "qqqq") {
			t.Fatalf("%q: the refusal repeats the word: %q", args, h.stderr())
		}
	}
	if got := recordOf(t, h).Args; len(got) != 0 {
		t.Fatalf("args %q", got)
	}
}

package tokenfailover

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newState(t *testing.T) state {
	t.Helper()

	st := state{dir: filepath.Join(t.TempDir(), "token-failover")}
	if err := st.ensure(); err != nil {
		t.Fatal(err)
	}

	return st
}

type hold struct {
	until int64
	held  bool
}

func holdOf(t *testing.T, st state, token string, at int64) hold {
	t.Helper()

	until, held, err := st.exhaustedUntil(token, at)
	if err != nil {
		t.Fatal(err)
	}

	return hold{until: until, held: held}
}

// C1: a token noted used up is held until its reset, or five hours when none is given, and a
// default hold never shortens a later noted time.
func TestExhaustedNotes(t *testing.T) {
	st := newState(t)

	if got := holdOf(t, st, "alpha", now); got.held {
		t.Fatal("nothing was noted, yet it is held")
	}

	if err := st.noteExhausted("alpha", 0, now); err != nil {
		t.Fatal(err)
	}

	if got := holdOf(t, st, "alpha", now); !got.held || got.until != now+5*3600 {
		t.Fatalf("default hold: %+v", got)
	}

	later := now + 20*3600
	if err := st.noteExhausted("alpha", later, now); err != nil {
		t.Fatal(err)
	}

	if err := st.noteExhausted("alpha", 0, now); err != nil {
		t.Fatal(err)
	}

	if got := holdOf(t, st, "alpha", now); got.until != later {
		t.Fatalf("a default hold shortened %d to %d", later, got.until)
	}

	// The file is one epoch line, as the older tool writes and reads it.
	raw, err := os.ReadFile(filepath.Join(st.dir, "exhausted", "alpha"))
	if err != nil || strings.TrimSpace(string(raw)) != "1796803200" {
		t.Fatalf("file %q %v", raw, err)
	}

	if got := holdOf(t, st, "alpha", later+1); got.held {
		t.Fatal("a note past its time still holds")
	}
}

// C1: cooldown/<session> is `<created> <first seen> <jitter>`.
func TestCooldownFile(t *testing.T) {
	st := newState(t)

	if _, found, err := st.cooldown("ccy-a"); err != nil || found {
		t.Fatalf("none: %v %v", found, err)
	}

	want := cooldown{created: "1700000000", first: now, jitter: 42}
	if err := st.setCooldown("ccy-a", want); err != nil {
		t.Fatal(err)
	}

	got, found, err := st.cooldown("ccy-a")
	if err != nil || !found || got != want {
		t.Fatalf("got %+v %v %v", got, found, err)
	}

	raw, err := os.ReadFile(filepath.Join(st.dir, "cooldown", "ccy-a"))
	if err != nil || strings.TrimSpace(string(raw)) != "1700000000 1796731200 42" {
		t.Fatalf("file %q %v", raw, err)
	}

	if err := os.WriteFile(filepath.Join(st.dir, "cooldown", "ccy-b"), []byte("garbage\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, found, err := st.cooldown("ccy-b"); err == nil || found {
		t.Fatalf("an unreadable record read as one: %v %v", found, err)
	}

	if err := st.clearCooldown("ccy-a"); err != nil {
		t.Fatal(err)
	}

	if _, found, err := st.cooldown("ccy-a"); err != nil || found {
		t.Fatalf("cleared record: %v %v", found, err)
	}

	if err := st.clearCooldown("ccy-a"); err != nil {
		t.Fatalf("clearing what is not there is not an error: %v", err)
	}
}

// C1: moved/<session> is a copy of a session record.
func TestMovedCopies(t *testing.T) {
	st := newState(t)

	if _, found, err := st.moved("ccy-a"); err != nil || found {
		t.Fatalf("none: %v %v", found, err)
	}

	if err := st.keepMoved("ccy-a", []byte("ccy-session-record 1\nname=ccy-a\n")); err != nil {
		t.Fatal(err)
	}

	data, found, err := st.moved("ccy-a")
	if err != nil || !found || !strings.HasPrefix(string(data), "ccy-session-record 1") {
		t.Fatalf("got %q %v %v", data, found, err)
	}

	if err := st.dropMoved("ccy-a"); err != nil {
		t.Fatal(err)
	}

	if _, found, err := st.moved("ccy-a"); err != nil || found {
		t.Fatalf("dropped copy: %v %v", found, err)
	}
}

// E6, C1: one run at a time; the lock is the same file the older tool locks.
func TestLockIsExclusive(t *testing.T) {
	st := newState(t)

	first, err := st.lock()
	if err != nil {
		t.Fatal(err)
	}

	if _, err := st.lock(); err == nil {
		t.Fatal("two runs held the lock at once")
	}

	if err := first.release(); err != nil {
		t.Fatal(err)
	}

	again, err := st.lock()
	if err != nil {
		t.Fatalf("a released lock was not free: %v", err)
	}

	if err := again.release(); err != nil {
		t.Fatal(err)
	}
}

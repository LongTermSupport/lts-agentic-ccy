package registry

import (
	"bytes"
	"errors"
	"testing"
)

// A record's bytes are kept and put back whole, so a move that fails can restore what it changed.
func TestRawKeepsAndPutsBackARecord(t *testing.T) {
	store := New(t.TempDir())
	rec := Record{Name: "ccy-a", Dir: "/srv/work/proj-a", Launcher: "ccy", Prefix: "ccy", Restore: true}

	if err := store.Write(rec); err != nil {
		t.Fatal(err)
	}

	raw, err := store.Raw("ccy-a")
	if err != nil {
		t.Fatal(err)
	}

	if err := store.RemoveSession("ccy-a"); err != nil {
		t.Fatal(err)
	}

	if err := store.PutRaw("ccy-a", raw); err != nil {
		t.Fatal(err)
	}

	again, err := store.Raw("ccy-a")
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(raw, again) {
		t.Fatalf("put back %q, kept %q", again, raw)
	}
}

func TestRawRefusesAnUnsafeName(t *testing.T) {
	store := New(t.TempDir())

	if _, err := store.Raw("../x"); err == nil {
		t.Fatal("a name outside the registry was read")
	}

	if err := store.PutRaw("../x", []byte("x")); err == nil {
		t.Fatal("a name outside the registry was written")
	}
}

func TestRawOfAbsentRecord(t *testing.T) {
	store := New(t.TempDir())

	if _, err := store.Raw("ccy-a"); !errors.Is(err, ErrNoRecord) {
		t.Fatalf("got %v, want ErrNoRecord", err)
	}
}

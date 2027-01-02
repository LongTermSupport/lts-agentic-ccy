package ccystart

import (
	"errors"
	"io"
	"testing"
)

func TestTheFirstFailedWriteIsKeptAndNothingIsWrittenAfterIt(t *testing.T) {
	r, w := io.Pipe()
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	s := &start{Session: Session{Stderr: w}}
	s.sayf("one")
	first := s.failed
	s.sayf("two")
	if first == nil || !errors.Is(s.failed, first) {
		t.Fatalf("failed: %v then %v", first, s.failed)
	}
}

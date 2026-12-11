package teams

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// `seats conversation` says a failure to read its directory, to print the id and to say anything,
// each as a failure of its own.
func TestSeatConversationFailsWhenItCannotReadWriteOrSay(t *testing.T) {
	checkout := t.TempDir()
	plantV1Seat(t, checkout, "ccy-proj", "dev1", "team-a", seatConvID)

	c, out, errOut := seatConversation(checkout)
	c.Getwd = func() (string, error) { return "", errors.New("the directory is gone") }
	if code := c.Run([]string{"dev1@team-a"}); code != term.ExitFailure || out.Len() != 0 ||
		!strings.Contains(errOut.String(), "the working directory") {
		t.Errorf("no working directory: exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}

	c, out, errOut = seatConversation(checkout)
	c.Stdout = failingWriter{}
	if code := c.Run([]string{"dev1@team-a"}); code != term.ExitFailure || out.Len() != 0 ||
		!strings.Contains(errOut.String(), "could not print the id") {
		t.Errorf("stdout closed: exit %d, stderr %q", code, errOut.String())
	}

	c, out, errOut = seatConversation(checkout)
	c.Stdout = failingWriter{}
	if code := c.Run([]string{"dev1@team-a", "--set", seatConvID}); code != term.ExitFailure || out.Len() != 0 ||
		!strings.Contains(errOut.String(), "could not print the id") {
		t.Errorf("--set with stdout closed: exit %d, stderr %q", code, errOut.String())
	}

	c, out, errOut = seatConversation(checkout)
	if code := c.Run([]string{"not-a-list"}); code != term.ExitFailure || out.Len() != 0 || errOut.Len() == 0 {
		t.Errorf("a list that names no seat: exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}

	c, out, errOut = seatConversation(checkout)
	c.Stderr = failingWriter{}
	if code := c.Run(nil); code != term.ExitFailure || out.Len() != 0 || errOut.Len() != 0 {
		t.Errorf("stderr closed: exit %d, want %d (stdout %q, stderr %q)", code, term.ExitFailure, out.String(), errOut.String())
	}
}

// `seats recent` says what went wrong in each step it takes after the person has chosen.
func TestSeatRecentFailsWhenItCannotPrintPickOrStart(t *testing.T) {
	ctx := context.Background()

	r := newRecentRig()
	r.interactive = false
	r.c.Stdout = failingWriter{}
	if code := r.c.Run(ctx, nil); code != term.ExitFailure || !strings.Contains(r.errOut.String(), "could not print the list") {
		t.Errorf("stdout closed: exit %d, stderr %q", code, r.errOut.String())
	}

	r = newRecentRig()
	r.interactive = false
	r.c.Stderr = failingWriter{}
	if code := r.c.Run(ctx, nil); code != term.ExitFailure || r.errOut.Len() != 0 {
		t.Errorf("stderr closed: exit %d, want %d (stderr %q)", code, term.ExitFailure, r.errOut.String())
	}

	r = newRecentRig()
	r.pickErr = errors.New("the picker broke")
	if code := r.c.Run(ctx, nil); code != term.ExitFailure || !strings.Contains(r.errOut.String(), "the picker broke") {
		t.Errorf("a picker that failed: exit %d, stderr %q", code, r.errOut.String())
	}

	r = newRecentRig()
	r.choosing(t, "fix the build")
	r.c.Stderr = failingWriter{}
	if code := r.c.Run(ctx, nil); code != term.ExitFailure || len(r.execs) != 0 {
		t.Errorf("stderr closed before the start: exit %d, launched %v", code, r.execs)
	}

	r = newRecentRig()
	r.choosing(t, "fix the build")
	r.execErr = errors.New("no such file")
	if code := r.c.Run(ctx, nil); code != term.ExitFailure || !strings.Contains(r.errOut.String(), "could not be started: no such file") {
		t.Errorf("a launcher that could not start: exit %d, stderr %q", code, r.errOut.String())
	}
}

// `internal checkout-pin` with no verb is internal's usage error.
func TestCheckoutPinWithNoVerbIsUsage(t *testing.T) {
	h := newHarness(t)
	if code := h.app.Run([]string{"internal", "checkout-pin"}); code != term.ExitUsage {
		t.Errorf("exit %d, want %d: %s", code, term.ExitUsage, h.ErrOut.String())
	}
}

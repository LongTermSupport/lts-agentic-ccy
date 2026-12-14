package screenwatch_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screenwatch"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func rig(f *execx.Fake) screenwatch.TmuxScreens {
	tm := &tmuxccy.Tmux{Runner: f, Term: &term.Term{Err: &bytes.Buffer{}, IsTerminal: func(any) bool { return false }, Getenv: func(string) string { return "" }}}
	return screenwatch.TmuxScreens{Tmux: tm}
}

func okRes(out string) execx.Result { return execx.Result{Stdout: []byte(out)} }

func TestCaptureReadsThePaneWithItsEscapes(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"tmux", "-L", "ccy", "capture-pane", "-p", "-e", "-t", "=seat-a:"}, okRes("the pane"))
	got, err := rig(f).Capture(context.Background(), "seat-a")
	if err != nil || got != "the pane" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func TestACaptureOfASessionThatIsGoneIsErrGone(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"tmux", "-L", "ccy", "capture-pane"}, execx.Result{Stderr: []byte("can't find pane: seat-a"), ExitCode: 1})
	_, err := rig(f).Capture(context.Background(), "seat-a")
	if !errors.Is(err, screenwatch.ErrGone) {
		t.Fatalf("err %v, want ErrGone", err)
	}
}

func TestACaptureThatFailsOtherwiseIsAnErrorNotGone(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"tmux", "-L", "ccy", "capture-pane"}, execx.Result{Stderr: []byte("protocol version mismatch"), ExitCode: 1})
	_, err := rig(f).Capture(context.Background(), "seat-a")
	if err == nil || errors.Is(err, screenwatch.ErrGone) {
		t.Fatalf("err %v, want a plain failure", err)
	}
}

func TestClientActiveIsTheNewestClientsActivityAndZeroWithNone(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"tmux", "-L", "ccy", "list-clients", "-t", "=seat-a"}, okRes("/dev/pts/1 1000\n/dev/pts/2 1700\n"))
	f.On([]string{"tmux", "-L", "ccy", "list-clients", "-t", "=seat-b"}, okRes(""))
	scr := rig(f)
	got, err := scr.ClientActive(context.Background(), "seat-a")
	if err != nil || !got.Equal(time.Unix(1700, 0)) {
		t.Fatalf("seat-a: %v, %v", got, err)
	}
	none, err := scr.ClientActive(context.Background(), "seat-b")
	if err != nil || !none.IsZero() {
		t.Fatalf("seat-b: %v, %v", none, err)
	}
}

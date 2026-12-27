package heldsession_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/heldsession"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
)

type server struct {
	over                         map[string]bool
	text                         string
	readErr, captureErr, killErr error
	closed                       []string
}

func (s *server) DeadSessions(context.Context) (map[string]bool, error) { return s.over, s.readErr }

func (s *server) CapturePane(context.Context, string, bool) (string, error) {
	return s.text, s.captureErr
}

func (s *server) KillSession(_ context.Context, name string) error {
	if s.killErr == nil {
		s.closed = append(s.closed, name)
	}
	return s.killErr
}

func TestCloseSaysTheLastLinesWithoutAnythingTokenShaped(t *testing.T) {
	long := strings.Repeat("x", 40)
	s := &server{over: map[string]bool{"a": true}, text: "1\n2\n\n3\n4\n5\nrefused " + long + " sk-ant-short\n"}
	got, err := heldsession.Close(t.Context(), s, "a")
	want := "  2\n  3\n  4\n  5\n  refused [not shown] [not shown]"
	if err != nil || !got.Closed || got.Lines != want || got.CaptureErr != nil || !slices.Equal(s.closed, []string{"a"}) {
		t.Fatalf("got %+v, %v, closed %v", got, err, s.closed)
	}
	s = &server{over: map[string]bool{"a": true}, text: strings.Repeat("ab ", 100)}
	got, err = heldsession.Close(t.Context(), s, "a")
	if err != nil || len([]rune(got.Lines)) != 203 || !strings.HasSuffix(got.Lines, "…") {
		t.Fatalf("a long line: got %+v, %v", got, err)
	}
}

func TestCloseLeavesASessionThatIsNotOver(t *testing.T) {
	s := &server{over: map[string]bool{}}
	got, err := heldsession.Close(t.Context(), s, "a")
	if err != nil || got.Closed || len(s.closed) != 0 {
		t.Fatalf("got %+v, %v, closed %v", got, err, s.closed)
	}
}

func TestCloseSaysWhichStepFailed(t *testing.T) {
	boom := errors.New("boom")
	over := map[string]bool{"a": true}
	if _, err := heldsession.Close(t.Context(), &server{readErr: boom}, "a"); !errors.Is(err, heldsession.ErrRead) || !errors.Is(err, boom) {
		t.Errorf("a failed read: %v", err)
	}
	if _, err := heldsession.Close(t.Context(), &server{over: over, killErr: boom}, "a"); !errors.Is(err, heldsession.ErrClose) || !errors.Is(err, boom) {
		t.Errorf("a failed kill: %v", err)
	}
	got, err := heldsession.Close(t.Context(), &server{over: over, killErr: tmuxccy.ErrSessionGone}, "a")
	if err != nil || !got.Closed {
		t.Errorf("a session already gone: %+v, %v", got, err)
	}
	got, err = heldsession.Close(t.Context(), &server{over: over, captureErr: boom}, "a")
	if err != nil || !got.Closed || !errors.Is(got.CaptureErr, boom) || got.Lines != "" {
		t.Errorf("an unreadable pane: %+v, %v", got, err)
	}
}

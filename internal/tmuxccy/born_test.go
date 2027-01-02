package tmuxccy_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/tmuxccy"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Born is each session's name, creation time and start directory, the path keeping its spaces.
func TestBornReadsNameCreationAndPath(t *testing.T) {
	f := &execx.Fake{}
	f.On(listArgs, execx.Result{Stdout: []byte("ccy-a:1700000000:/srv/my proj\n:ccy-b:1700000001:\n\n")})

	got, err := newTmux(f).Born(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	want := []tmuxccy.Born{{Name: "ccy-a", Created: "1700000000", Path: "/srv/my proj"}, {Name: "ccy-b", Created: "1700000001", Over: true}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	call := f.Calls()[0]
	format := call.Args[len(call.Args)-1]
	if !strings.Contains(format, "pane_dead") || !strings.HasSuffix(format, "#{session_name}:#{session_created}:#{session_path}") {
		t.Fatalf("argv %v", call.Args)
	}
}

// No server is no session; any other failure, and a line with no creation field, is an error.
func TestBornNoServerIsEmptyAndOtherFailuresAreErrors(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"tmux"}, fail("no server running on /tmp/tmux-1/ccy"))

	if got, err := newTmux(f).Born(context.Background()); err != nil || len(got) != 0 {
		t.Fatalf("no server: %v %v", got, err)
	}

	f = &execx.Fake{}
	f.On([]string{"tmux"}, fail("permission denied"))

	if _, err := newTmux(f).Born(context.Background()); err == nil {
		t.Fatal("a refused list read as no session")
	}

	f = &execx.Fake{}
	f.On(listArgs, execx.Result{Stdout: []byte("lonely\n")})

	if _, err := newTmux(f).Born(context.Background()); err == nil {
		t.Fatal("an unreadable line was accepted")
	}
}

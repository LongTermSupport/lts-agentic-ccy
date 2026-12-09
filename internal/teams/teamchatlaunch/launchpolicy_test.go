package teamchatlaunch

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/launchpolicy"
)

var errPolicy = errors.New("the policy refuses")

func TestLaunchWritesThePolicyBesideDesired(t *testing.T) {
	w := newLaunchWorld(t)
	want := launchpolicy.Policy{Role: "worker", Floor: "opus-5.5", FloorEffort: "medium", Model: "claude-opus-5-5", Effort: "high"}
	w.launch.Policy = func(_ context.Context, chosen []Chosen) (launchpolicy.Policy, error) {
		if len(chosen) != 1 || chosen[0].Team.String() != "alpha" {
			t.Fatalf("chosen %+v", chosen)
		}
		return want, nil
	}
	session := mustSession(t, "s1")
	taken, err := w.launch.Take(context.Background(), session, "1@alpha", nil, true)
	if err != nil || taken.Policy != want {
		t.Fatalf("Take = %+v, %v", taken, err)
	}
	got, err := launchpolicy.Read(w.launch.Store.Control(session))
	if err != nil || got != want {
		t.Fatalf("file = %v, %v", got, err)
	}
}

func TestLaunchWithNoPolicySourceWritesNoFileAndChangesNothing(t *testing.T) {
	w := newLaunchWorld(t)
	session := mustSession(t, "s1")
	taken, err := w.launch.Take(context.Background(), session, "1@alpha", nil, true)
	if err != nil || taken.Policy != (launchpolicy.Policy{}) {
		t.Fatalf("Take = %+v, %v", taken, err)
	}
	if _, err = os.Stat(filepath.Join(w.launch.Store.Control(session), launchpolicy.File)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a policy file was written: %v", err)
	}
}

func TestLaunchWithAZeroPolicyRemovesAStaleFile(t *testing.T) {
	w := newLaunchWorld(t)
	session := mustSession(t, "s1")
	dir := w.launch.Store.Control(session)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := launchpolicy.Write(dir, launchpolicy.Policy{Role: "worker", Floor: "opus-5.5", FloorEffort: "low"}); err != nil {
		t.Fatal(err)
	}
	w.launch.Policy = func(context.Context, []Chosen) (launchpolicy.Policy, error) { return launchpolicy.Policy{}, nil }
	if _, err := w.launch.Take(context.Background(), session, "1@alpha", nil, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, launchpolicy.File)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the stale policy stayed: %v", err)
	}
}

func TestLaunchRefusedByThePolicyTakesNothing(t *testing.T) {
	w := newLaunchWorld(t)
	w.launch.Policy = func(context.Context, []Chosen) (launchpolicy.Policy, error) {
		return launchpolicy.Policy{}, errPolicy
	}
	session := mustSession(t, "s1")
	if _, err := w.launch.Take(context.Background(), session, "1@alpha", nil, true); !errors.Is(err, errPolicy) {
		t.Fatalf("got %v", err)
	}
	if w.taker.took != nil {
		t.Fatalf("took %+v", w.taker.took)
	}
	if _, err := os.Stat(w.launch.Store.DesiredFile(session)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("desired written: %v", err)
	}
}

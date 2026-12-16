package restartvm

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeHost struct {
	present  map[string]bool
	existErr map[string]error
	exits    map[string]int
	exitErr  map[string]error
}

func (f fakeHost) Exists(path string) (bool, error) {
	if err := f.existErr[path]; err != nil {
		return false, err
	}
	return f.present[path], nil
}

func (f fakeHost) Exit(_ context.Context, argv []string) (int, error) {
	key := strings.Join(argv, " ")
	if err := f.exitErr[key]; err != nil {
		return 0, err
	}
	return f.exits[key], nil
}

func TestNothingBusyAndNothingDeclaredLetsTheRebootGoOn(t *testing.T) {
	got, err := CheckReboot(context.Background(), RebootConfig{}, fakeHost{})

	if err != nil || len(got.Busy) != 0 || len(got.Wanted) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestAScheduledShutdownFromAnotherToolIsBusyWithoutBeingDeclared(t *testing.T) {
	host := fakeHost{present: map[string]bool{ScheduledShutdownPath: true}}

	got, err := CheckReboot(context.Background(), RebootConfig{}, host)

	if err != nil || len(got.Busy) != 1 || !strings.Contains(got.Busy[0], "shutdown is already scheduled") {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestADeclaredPathBlocksWhileItExistsAndNotWhenItIsGone(t *testing.T) {
	cfg := RebootConfig{BusyPaths: []string{"/run/example/sweep.lock", "/var/lib/example/holder"}}
	host := fakeHost{present: map[string]bool{"/run/example/sweep.lock": true}}

	got, err := CheckReboot(context.Background(), cfg, host)

	if err != nil || len(got.Busy) != 1 || !strings.Contains(got.Busy[0], "/run/example/sweep.lock") {
		t.Fatalf("got %+v, %v: only the path that exists is in the way", got, err)
	}
}

func TestADeclaredCommandBlocksOnExitZeroAndLetsGoOnExitOne(t *testing.T) {
	cfg := RebootConfig{BusyCommands: [][]string{{"/bin/drain", "--quiet"}, {"/bin/other"}}}
	host := fakeHost{exits: map[string]int{"/bin/drain --quiet": 0, "/bin/other": 1}}

	got, err := CheckReboot(context.Background(), cfg, host)

	if err != nil || len(got.Busy) != 1 || !strings.Contains(got.Busy[0], "/bin/drain") {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestACommandThatNeitherSaysBusyNorClearIsAFailureNotAPass(t *testing.T) {
	cfg := RebootConfig{BusyCommands: [][]string{{"/bin/drain"}}}

	_, err := CheckReboot(context.Background(), cfg, fakeHost{exits: map[string]int{"/bin/drain": 2}})
	if err == nil || !strings.Contains(err.Error(), "/bin/drain") {
		t.Errorf("exit 2: err %v, want a failure naming the command", err)
	}

	_, err = CheckReboot(context.Background(), cfg, fakeHost{exitErr: map[string]error{"/bin/drain": errors.New("no such file")}})
	if err == nil || !strings.Contains(err.Error(), "/bin/drain") {
		t.Errorf("not startable: err %v, want a failure naming the command", err)
	}
}

func TestAPathThatCannotBeLookedAtIsAFailureNotAPass(t *testing.T) {
	cfg := RebootConfig{BusyPaths: []string{"/run/example/sweep.lock"}}
	host := fakeHost{existErr: map[string]error{"/run/example/sweep.lock": errors.New("permission denied")}}

	_, err := CheckReboot(context.Background(), cfg, host)

	if err == nil || !strings.Contains(err.Error(), "/run/example/sweep.lock") {
		t.Fatalf("err = %v", err)
	}
}

func TestAWantedFlagIsShownAndNeverBlocks(t *testing.T) {
	cfg := RebootConfig{WantedPaths: []string{"/var/run/reboot-required", "/var/run/other"}}
	host := fakeHost{present: map[string]bool{"/var/run/reboot-required": true}}

	got, err := CheckReboot(context.Background(), cfg, host)

	if err != nil || len(got.Busy) != 0 || len(got.Wanted) != 1 || !strings.Contains(got.Wanted[0], "/var/run/reboot-required") {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestEveryBusySignalIsReportedNotOnlyTheFirst(t *testing.T) {
	cfg := RebootConfig{BusyPaths: []string{"/a", "/b"}}
	host := fakeHost{present: map[string]bool{"/a": true, "/b": true, ScheduledShutdownPath: true}}

	got, err := CheckReboot(context.Background(), cfg, host)

	if err != nil || len(got.Busy) != 3 {
		t.Fatalf("got %+v, %v: the table of what holds the reboot off names each", got, err)
	}
}

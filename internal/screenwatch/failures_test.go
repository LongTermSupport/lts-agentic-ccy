package screenwatch_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/screenwatch"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const (
	record1 = `{"v":1,"team":"t","seat":"worker.7+host.podman","reason":"bounced","at_ms":1000000,"item":"i-1"}`
	record2 = `{"v":1,"team":"t","seat":"worker.8+host.podman","reason":"no-receipt","at_ms":1000500,"item":"i-2"}`
)

func sessionOf(seat string) (string, bool) {
	switch seat {
	case "worker.7+host.podman":
		return "ccy-a", true
	case "worker.8+host.podman":
		return "ccy-b", true
	}
	return "", false
}

func watch(f *execx.Fake) *screenwatch.FailureWatch {
	return screenwatch.NewFailureWatch(f, "t", sessionOf, 20*time.Second)
}

func TestTheVerbIsAskedForTheTeamsFailuresSinceTheStartAndYieldsEachOnce(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"teamchat", "failures"}, execx.Result{Stdout: []byte(record1 + "\n" + record2 + "\n")})
	w := watch(f)
	got, err := w.Poll(context.Background(), time.UnixMilli(1001000))
	if err != nil || len(got.Failures) != 2 || got.Failures[0].Session != "ccy-a" || got.Failures[1].Session != "ccy-b" {
		t.Fatalf("got %+v, %v", got, err)
	}
	line := f.Calls()[0].Line()
	for _, want := range []string{"--team t", "--all-members", "--since 0"} {
		if !strings.Contains(line, want) {
			t.Errorf("verb call %q lacks %q", line, want)
		}
	}
	again, err := w.Poll(context.Background(), time.UnixMilli(1021000))
	if err != nil || len(again.Failures) != 0 {
		t.Fatalf("a failure seen twice: %+v, %v", again, err)
	}
}

func TestTheNextReadOverlapsTheLastBySixtySecondsBecauseAtMsIsTheWriteTime(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"teamchat", "failures"}, execx.Result{Stdout: []byte(record1 + "\n")})
	w := watch(f)
	if _, err := w.Poll(context.Background(), time.UnixMilli(1001000)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Poll(context.Background(), time.UnixMilli(1021000)); err != nil {
		t.Fatal(err)
	}
	if line := f.Calls()[1].Line(); !strings.Contains(line, "--since 940000") {
		t.Fatalf("second call %q, want --since 940000 (newest at_ms 1000000 less 60 s)", line)
	}
}

func TestARecordOfAnotherVersionIsCountedRejectedAndDoesNotBlindTheFeed(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"teamchat", "failures"}, execx.Result{Stdout: []byte(`{"v":2,"team":"t","seat":"s","reason":"bounced","at_ms":1,"item":"x"}` + "\n" + record1 + "\n")})
	got, err := watch(f).Poll(context.Background(), time.UnixMilli(1001000))
	if err != nil || got.Rejected != 1 || len(got.Failures) != 1 {
		t.Fatalf("got %+v, %v: a record of a version this does not read is counted, and the rest are read", got, err)
	}
}

func TestASeatThatMapsToNoSessionIsReportedNeverGuessed(t *testing.T) {
	f := &execx.Fake{}
	other := strings.Replace(record1, "worker.7+host.podman", "guest.3+lxc", 1)
	f.On([]string{"teamchat", "failures"}, execx.Result{Stdout: []byte(other + "\n")})
	got, err := watch(f).Poll(context.Background(), time.UnixMilli(1001000))
	if err != nil || len(got.Failures) != 0 || len(got.Unmapped) != 1 || got.Unmapped[0] != "guest.3+lxc" {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestARecordFromTheFutureOfAnotherTeamOrWithNoSeatIsRejectedAndNeverMovesTheCursor(t *testing.T) {
	forged := `{"v":1,"team":"t","seat":"worker.7+host.podman","reason":"bounced","at_ms":99999999999999,"item":"i-9"}`
	other := `{"v":1,"team":"other","seat":"worker.7+host.podman","reason":"bounced","at_ms":1000100,"item":"i-8"}`
	noSeat := `{"v":1,"team":"t","seat":"","reason":"bounced","at_ms":1000100,"item":"i-7"}`
	noItem := `{"v":1,"team":"t","seat":"worker.7+host.podman","reason":"bounced","at_ms":1000100,"item":""}`
	f := &execx.Fake{}
	f.On([]string{"teamchat", "failures"}, execx.Result{Stdout: []byte(strings.Join([]string{forged, other, noSeat, noItem, record1}, "\n") + "\n")})
	w := watch(f)
	got, err := w.Poll(context.Background(), time.UnixMilli(1001000))
	if err != nil || len(got.Failures) != 1 || got.Failures[0].Item != "i-1" || got.Rejected != 4 {
		t.Fatalf("got %+v, %v: want the one good record and four rejected", got, err)
	}
	if _, err := w.Poll(context.Background(), time.UnixMilli(1021000)); err != nil {
		t.Fatal(err)
	}
	if line := f.Calls()[1].Line(); !strings.Contains(line, "--since 940000") {
		t.Fatalf("second read %q: a forged record moved the cursor", line)
	}
}

func TestALineThatIsNotJSONIsCountedAndTheRestAreStillRead(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"teamchat", "failures"}, execx.Result{Stdout: []byte("not json\n" + record1 + "\n")})
	got, err := watch(f).Poll(context.Background(), time.UnixMilli(1001000))
	if err != nil || len(got.Failures) != 1 || got.Rejected != 1 {
		t.Fatalf("got %+v, %v: one bad line must not blind the cycle", got, err)
	}
}

func TestExitThreeIsPartialDataAndAHungVerbIsAMissedCycle(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"teamchat", "failures"}, execx.Result{Stdout: []byte(record1 + "\n"), ExitCode: 3})
	got, err := watch(f).Poll(context.Background(), time.UnixMilli(1001000))
	if err != nil || !got.Partial || len(got.Failures) != 1 {
		t.Fatalf("exit 3: %+v, %v", got, err)
	}
	hung := &execx.Fake{}
	hung.OnError([]string{"teamchat", "failures"}, context.DeadlineExceeded)
	w := watch(hung)
	_, err = w.Poll(context.Background(), time.UnixMilli(1001000))
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err %v, want the timeout carried", err)
	}
}

func TestAnyOtherExitIsAnError(t *testing.T) {
	f := &execx.Fake{}
	f.On([]string{"teamchat", "failures"}, execx.Result{Stderr: []byte("teamchat: no such team"), ExitCode: 11})
	if _, err := watch(f).Poll(context.Background(), time.UnixMilli(5)); err == nil || !strings.Contains(err.Error(), "no such team") {
		t.Fatalf("err %v", err)
	}
}

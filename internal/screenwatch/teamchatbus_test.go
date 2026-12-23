package screenwatch

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

var noticeVerb = []string{"teamchat", "notice"}

func okFake() *execx.Fake {
	f := &execx.Fake{}
	f.On(noticeVerb, execx.Result{})
	return f
}

func stuckNotice() Notice {
	return Notice{Kind: NoticeStuck, Seat: "worker.7+host", Team: "team-a", Lines: []string{"cause: abnormal", "held: 3m"}}
}

func TestANoticeIsPostedByTheVerbWithItsKindSeatTeamAndTextOnStdin(t *testing.T) {
	fake := okFake()
	bus := NewTeamchatBus(fake)
	if err := bus.Notify(context.Background(), stuckNotice()); err != nil {
		t.Fatal(err)
	}
	calls := fake.Calls()
	if len(calls) != 1 || calls[0].Name != "teamchat" {
		t.Fatalf("calls %+v", calls)
	}
	want := "notice --kind stuck --seat worker.7+host --team team-a"
	if got := strings.Join(calls[0].Args, " "); got != want {
		t.Fatalf("args %q, want %q", got, want)
	}
	text, err := io.ReadAll(calls[0].Stdin)
	if err != nil {
		t.Fatal(err)
	}
	if string(text) != "cause: abnormal\nheld: 3m\n" {
		t.Fatalf("stdin %q", text)
	}
}

func TestADetectorDownNoticeIsOneWhyCodeWithNoSeat(t *testing.T) {
	fake := okFake()
	n := Notice{Kind: NoticeDetectorDown, Team: "team-a", Lines: []string{"why: state-unusable"}}

	if err := NewTeamchatBus(fake).Notify(context.Background(), n); err != nil {
		t.Fatal(err)
	}

	call := fake.Calls()[0]
	if got := strings.Join(call.Args, " "); got != "notice --kind detector-down --team team-a" {
		t.Fatalf("args %q", got)
	}

	text, err := io.ReadAll(call.Stdin)
	if err != nil || string(text) != "why: state-unusable\n" {
		t.Fatalf("stdin %q, %v: the verb takes one why code from its closed set, nothing else", text, err)
	}
}

func TestAnEpisodeNoticeCarriesItsIdSoARetryIsNotASecondNotice(t *testing.T) {
	fake := okFake()
	n := stuckNotice()
	n.ID = "worker.7-host-1797249600"

	if err := NewTeamchatBus(fake).Notify(context.Background(), n); err != nil {
		t.Fatal(err)
	}

	want := "notice --kind stuck --seat worker.7+host --team team-a --id worker.7-host-1797249600"
	if got := strings.Join(fake.Calls()[0].Args, " "); got != want {
		t.Fatalf("args %q, want %q", got, want)
	}
}

func TestADigestHasNoSeatArgument(t *testing.T) {
	fake := okFake()
	n := Notice{Kind: NoticeDigest, Team: "team-a", Lines: []string{"count: 2", "seat: worker.1+host", "seat: worker.2+host"}}
	if err := NewTeamchatBus(fake).Notify(context.Background(), n); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(fake.Calls()[0].Args, " "); got != "notice --kind digest --team team-a" {
		t.Fatalf("args %q", got)
	}
}

func TestAClearedNoticeIsSentAsItsOwnKind(t *testing.T) {
	n := Notice{Kind: NoticeCleared, Seat: "w", Team: "t", Lines: []string{"was: abnormal"}}
	fake := okFake()
	if err := NewTeamchatBus(fake).Notify(context.Background(), n); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(fake.Calls()[0].Args, " "); got != "notice --kind cleared --seat w --team t" {
		t.Fatalf("args %q: a recovery is never posted as a stuck notice", got)
	}
}

func TestEachRefusalOfTheVerbIsAnErrorNamingWhatItMeans(t *testing.T) {
	for code, want := range map[int]string{
		3: "refused",
		4: "not on the roster",
		5: "rate limited",
		6: "not reachable",
	} {
		fake := &execx.Fake{}
		fake.OnError(noticeVerb, &execx.ExitError{Code: code, Stderr: "why"})
		err := NewTeamchatBus(fake).Notify(context.Background(), stuckNotice())
		if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "why") {
			t.Errorf("exit %d: err %v, want %q and the stderr", code, err, want)
		}
	}
}

func TestAVerbThatFailsOtherwiseIsAnErrorToo(t *testing.T) {
	fake := &execx.Fake{}
	fake.OnError(noticeVerb, errors.New("no such command"))
	if err := NewTeamchatBus(fake).Notify(context.Background(), stuckNotice()); err == nil {
		t.Fatal("a failed run was taken as delivered")
	}
}

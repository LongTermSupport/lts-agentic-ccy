package teams

import (
	"errors"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/teamchatlaunch"
	"github.com/LongTermSupport/lts-agentic-teamchat/seat"
)

// The launch verbs Wire builds open the seat store the configuration names and stamp records
// with the production clock.
func TestTheLaunchVerbsAreWiredToTheStoreAndTheClock(t *testing.T) {
	v := newHarness(t).app.Launch
	taker, ok := v.Taker(seat.Config{}).(teamchatlaunch.StoreTaker)
	if !ok {
		t.Fatal("the taker is not the seat store's")
	}
	if taker.Notices != v.Stderr {
		t.Fatal("the taker's notices do not go to the diagnostic stream")
	}
	if holder, err := v.Holder(seat.Config{}); holder != nil || !errors.Is(err, seat.ErrConfig) {
		t.Fatalf("an incomplete store configuration opened: %v, %v", holder, err)
	}
	if v.NowMS() <= 0 {
		t.Fatal("the clock reads no time")
	}
}

// Register R59: the launch verbs judge a team's lifecycle; without it every seat is refused.
func TestTheLaunchVerbsJudgeATeamsLifecycle(t *testing.T) {
	if newHarness(t).app.Launch.Life == nil {
		t.Fatal("the launch verbs have no lifecycle wired")
	}
}

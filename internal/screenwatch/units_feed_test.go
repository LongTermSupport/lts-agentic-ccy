package screenwatch

import (
	"strings"
	"testing"
)

// Plan 00014 Task 3.3: the failed-delivery feed is switched on by the unit's command line, and only
// when the host asks for it, because a feed switched on where teamchat has no `failures` verb fails
// every cycle.
func TestTheFeedIsOnTheUnitsCommandLineOnlyWhenAsked(t *testing.T) {
	plain := Units(false)[0].Text
	fed := Units(true)[0].Text

	if strings.Contains(plain, "--feed") {
		t.Errorf("a unit nobody asked a feed of carries one:\n%s", plain)
	}

	if want := "ExecStart=%h/.local/bin/_ccy-session-screen-watch --feed\n"; !strings.Contains(fed, want) {
		t.Errorf("the unit lacks %q:\n%s", want, fed)
	}

	if strings.Replace(fed, " --feed", "", 1) != plain {
		t.Errorf("the feed changes more than the command line:\n%s\n---\n%s", plain, fed)
	}
}

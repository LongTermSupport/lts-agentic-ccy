package teamchatlaunch

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/term"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// A host seat's extra settings are cc's deny rules with the seat output style selected, for that
// launch only: the person's own settings are not written.
func TestCCRunSelectsTheSeatOutputStyleBesideTheDenyRules(t *testing.T) {
	w := newCC(t)
	writeTestFile(t, w.cc.TeamchatKit+"/plugin/teamchat/output-styles/seat.md", "---\nname: seat\n---\n")
	w.pool("repo.1+site.host")
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	if len(w.fg.extra) != 1 {
		t.Fatalf("extra settings %q", w.fg.extra)
	}
	data := strings.TrimSuffix(w.fg.extra[0], "|")
	var got struct {
		OutputStyle string `json:"outputStyle"`
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(data), &got); err != nil {
		t.Fatalf("%q: %v", data, err)
	}
	if got.OutputStyle != paths.OutputStyleName || !slices.Equal(got.Permissions.Deny, []string{"Read(~/.config/Element/**)"}) {
		t.Errorf("extra settings %s", data)
	}
	if strings.Contains(w.err.String(), styleWords) {
		t.Errorf("a seat with the style is told about it: %s", w.err)
	}
}

// The note comes after the take, so a launch that cannot say it ends its session.
func TestAStyleNoteThatCannotBeWrittenEndsTheSession(t *testing.T) {
	w := newCC(t)
	w.pool("repo.1+site.host")
	w.verbs.Stderr = brokenWriter{}
	code := w.verbs.Run(t.Context(), []string{"cc-run", w.tmp, w.checkout, "cc-s1", "4242", "1@alpha", "false", "--"})
	if code == term.ExitOK || len(w.fg.cmds) != 0 || !slices.Equal(w.forgot, []string{"cc-s1"}) {
		t.Fatalf("exit %d, started %+v, forgot %q", code, w.fg.cmds, w.forgot)
	}
}

// The host's kit is installed apart from ccy and may be older: the seat starts with the deny
// rules alone and the launch says so.
func TestCCRunWithAKitWithoutTheStyleStartsAsBeforeAndSaysSoOnce(t *testing.T) {
	w := newCC(t)
	w.pool("repo.1+site.host")
	if code := w.ccRun("cc-s1", "1@alpha", "false"); code != term.ExitOK {
		t.Fatalf("exit %d: %s", code, w.err)
	}
	if !slices.Equal(w.fg.extra, []string{denyJSON + "|"}) {
		t.Errorf("extra settings %q", w.fg.extra)
	}
	if n := strings.Count(w.err.String(), styleWords); n != 1 {
		t.Errorf("said %d times: %s", n, w.err)
	}
}

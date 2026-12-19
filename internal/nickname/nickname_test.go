package nickname

import (
	"strings"
	"testing"
)

func TestValidJudgesANicknameByTheTeamsLimits(t *testing.T) {
	cases := map[string]bool{
		"Reviewer":                     true,
		"Reviewer two":                 true,
		"build-bot_3":                  true,
		"Ünïcode wörd":                 true,
		strings.Repeat("a", 24):        true,
		strings.Repeat("ü", 24):        true,
		"":                             false,
		strings.Repeat("a", 25):        false,
		strings.Repeat("ü", 25):        false,
		"two\nlines":                   false,
		"bell\a":                       false,
		"esc\x1b[31m":                  false,
		"tab\there":                    false,
		"semi;colon":                   false,
		"dot.name":                     false,
		"lts-agentic-ccy.13+vm.podman": false,
	}
	for in, want := range cases {
		if got := Valid(in); got != want {
			t.Errorf("Valid(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestAHandleShapedWordIsNoNickname(t *testing.T) {
	if Valid("lts-agentic-ccy.13+home-lts-dev-vm.podman") {
		t.Fatal("a handle passed as a nickname")
	}
}

func TestLabelShowsTheNicknameNextToTheIdAndNeverInsteadOfIt(t *testing.T) {
	const id = "ccy-7a3"
	cases := []struct{ nick, want string }{
		{"", id},
		{"Reviewer", "Reviewer (" + id + ")"},
		{"bad\nname", id},
		{strings.Repeat("a", 30), id},
	}
	for _, c := range cases {
		if got := Label(id, c.nick); got != c.want {
			t.Errorf("Label(%q, %q) = %q, want %q", id, c.nick, got, c.want)
		}
		if !strings.Contains(Label(id, c.nick), id) {
			t.Errorf("the id is missing from %q", Label(id, c.nick))
		}
	}
}

func TestLookupFromAMapGivesNoneForAnUnknownHandle(t *testing.T) {
	look := FromMap(map[string]string{"a": "Alpha"})
	if look("a") != "Alpha" || look("b") != "" {
		t.Fatalf("a %q, b %q", look("a"), look("b"))
	}
	if FromMap(nil)("a") != "" {
		t.Fatal("a nil map names a seat")
	}
}

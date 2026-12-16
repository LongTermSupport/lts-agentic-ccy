package restartvm

import (
	"strings"
	"testing"
)

func TestParseGuestsReadsBothReachMethodsAndSkipsCommentsAndBlankLines(t *testing.T) {
	text := "# the guests a restart reaches\n\nguest-a lxc-attach worker\n  guest-b   ssh   worker@guest-b.example  \n"

	got, err := ParseGuests(text)
	if err != nil {
		t.Fatal(err)
	}
	want := []Guest{
		{Name: "guest-a", Method: ReachLXCAttach, Target: "worker"},
		{Name: "guest-b", Method: ReachSSH, Target: "worker@guest-b.example"},
	}
	if len(got) != len(want) || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseGuestsOfNothingIsNoGuestsAndNoError(t *testing.T) {
	got, err := ParseGuests("# nothing declared\n\n")

	if err != nil || len(got) != 0 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestParseGuestsRefusesWhatItCannotPlaceAndNamesTheLine(t *testing.T) {
	cases := map[string]string{
		"a method that is not known":      "guest-a rsh worker\n",
		"a line with no target":           "guest-a ssh\n",
		"a line with a fourth word":       "guest-a ssh worker extra\n",
		"a name that is not a plain name": "guest/a ssh worker\n",
		"a name starting with a dash":     "-guest ssh worker\n",
		"a target starting with a dash":   "guest-a ssh -oProxyCommand=x\n",
		"a target with a space or quote":  "guest-a ssh 'a b'\n",
		"the same guest twice":            "guest-a ssh one\nguest-a lxc-attach two\n",
	}
	for name, text := range cases {
		_, err := ParseGuests("# first line\n" + text)

		if err == nil || !strings.Contains(err.Error(), "line 2") && !strings.Contains(err.Error(), "line 3") {
			t.Errorf("%s: err %v: a declaration it cannot place must be refused with its line", name, err)
		}
	}
}

func TestAGuestIsReachedByTheMethodItDeclaresWithNoTerminal(t *testing.T) {
	lxc := Guest{Name: "guest-a", Method: ReachLXCAttach, Target: "worker"}
	ssh := Guest{Name: "guest-b", Method: ReachSSH, Target: "worker@guest-b.example"}

	gotLXC := lxc.Command([]string{"ccy-sessions", "verify", "--wait", "30"})
	gotSSH := ssh.Command([]string{"ccy-sessions", "verify", "--wait", "30"})

	wantLXC := "lxc-attach -n guest-a -- runuser -u worker -- ccy-sessions verify --wait 30"
	wantSSH := "ssh -T -o BatchMode=yes worker@guest-b.example -- ccy-sessions verify --wait 30"
	if gotLXC.Line() != wantLXC {
		t.Errorf("lxc-attach: %q, want %q", gotLXC.Line(), wantLXC)
	}
	if gotSSH.Line() != wantSSH {
		t.Errorf("ssh: %q, want %q (never -t: a terminal makes the guest wait for input)", gotSSH.Line(), wantSSH)
	}
}

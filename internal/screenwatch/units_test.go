package screenwatch

import (
	"strings"
	"testing"
)

func TestTheUnitIsOneLongRunningServiceThatRestartsAndStartsWithTheUserManager(t *testing.T) {
	units := Units(false)
	if len(units) != 1 || units[0].Name != ServiceName || units[0].Path != ".config/systemd/user/"+ServiceName {
		t.Fatalf("units %+v", units)
	}

	for _, want := range []string{
		"[Service]\n",
		"Environment=PATH=%h/.local/bin:/usr/local/bin:/usr/bin\n",
		"ExecStart=%h/.local/bin/_ccy-session-screen-watch\n",
		"Restart=always\n",
		"RestartSec=30\n",
		"RestartPreventExitStatus=78\n",
		"NoNewPrivileges=yes\n",
		"[Install]\nWantedBy=default.target\n",
	} {
		if !strings.Contains(units[0].Text, want) {
			t.Errorf("the unit lacks %q:\n%s", want, units[0].Text)
		}
	}

	if strings.Contains(units[0].Text, "Type=oneshot") {
		t.Error("the detector keeps state in memory between samples, so it is not a oneshot")
	}
}

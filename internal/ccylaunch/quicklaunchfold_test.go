package ccylaunch

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Quick Launch: the saved launch choices a launch takes (or, with nobody to ask, takes without
// asking). The launcher's load_launch_config and its Quick Launch block are cut out of the real
// launcher and run against the real Go front, which reads and writes the saved file.

// A launch that already says which token, key, network or token action it wants never enters Quick
// Launch: the saved choices are not offered, not taken, and not asked about, interactive or not.
func TestALaunchThatAlreadyChoosesNeverEntersQuickLaunch(t *testing.T) {
	w := newQlWorld(t)

	for _, c := range []struct {
		name string
		env  string
		want string
	}{
		{"--token", "QUICK_TOKEN=given", "token=given keys= no_ssh=false net= no_net=false"},
		{"--network", "QUICK_NETWORK=given_net", "token= keys= no_ssh=false net=given_net no_net=false"},
		{"--no-network", "QUICK_NO_NETWORK=true", "token= keys= no_ssh=false net= no_net=true"},
		{"--ssh-key", "QUICK_KEYS=/keys/given", "token= keys=/keys/given no_ssh=false net= no_net=false"},
		{"--no-ssh", "QUICK_NO_SSH=true", "token= keys= no_ssh=true net= no_net=false"},
		{"--create-token", "QUICK_CREATE_TOKEN=true", "token= keys= no_ssh=false net= no_net=false"},
		{"--update-token", "QUICK_UPDATE_TOKEN=true", "token= keys= no_ssh=false net= no_net=false"},
	} {
		for _, headless := range []bool{true, false} {
			res := w.run(headless, c.env)
			if res.choices != c.want || res.rc != 0 || res.prompted || strings.Contains(res.stderr, "Quick Launch") {
				t.Errorf("%s (headless %v): the saved choices are in play: %+v", c.name, headless, res)
			}
		}
	}
}

// What a taken saved network is marked as, so the launch knows the person did not name it.
func TestASavedNetworkTakenByQuickLaunchIsMarkedAsFromTheConfig(t *testing.T) {
	w := newQlWorld(t)

	if res := w.run(true); !res.netFromConfig {
		t.Errorf("a saved network taken: not marked as from the saved choices: %+v", res)
	}

	w.writeThroughFront(qlSaveText("personal", "/keys/id_a", "", ""))

	if res := w.run(true); res.netFromConfig {
		t.Errorf("no saved network: nothing to mark: %+v", res)
	}

	if res := w.run(true, "QUICK_NETWORK=given_net"); res.netFromConfig {
		t.Errorf("a named network is not from the saved choices: %+v", res)
	}
}

// A saved file missing any key of the format is not taken: an empty value is a choice, a missing
// line is a file ccy did not write.
func TestASavedFileMissingAKeyOfTheFormatIsNotTaken(t *testing.T) {
	w := newQlWorld(t)

	full := qlSaveText("personal", "/keys/id_a", "proj_net", "")

	for _, key := range []string{"LAST_TOKEN", "LAST_SSH_KEYS", "LAST_NETWORK", "LAST_TEAMS"} {
		var kept []string

		for _, line := range strings.Split(strings.TrimSuffix(full, "\n"), "\n") {
			if !strings.HasPrefix(line, key+"=") {
				kept = append(kept, line)
			}
		}

		if err := rootfs.WriteFile(w.conf, []byte(strings.Join(kept, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}

		res := w.run(false, "CCY_PIN_LEVEL=")
		if res.prompted || strings.Contains(res.choices, "personal") || !strings.Contains(res.stderr, "has no "+key+" line") {
			t.Errorf("a saved file with no %s line: %+v", key, res)
		}
	}
}

// The front is told whether anybody can be asked about changed choices: a headless launch, a
// restore and a launch with no terminal say unattended, an ordinary one attended.
func TestTheFrontIsToldWhetherTheLaunchIsAttended(t *testing.T) {
	w := newQlWorld(t)
	asked := filepath.Join(w.root, "front-asked.log")

	for _, c := range []struct {
		name     string
		headless bool
		env      []string
		want     string
	}{
		{"an ordinary launch", false, nil, "attended"},
		{"a headless launch", true, nil, "unattended"},
		{"a restore", false, []string{"QUICK_RESTORE=true"}, "unattended"},
		{"a launch with no terminal", false, []string{"QUICK_NOBODY=true"}, "unattended"},
	} {
		if err := rootfs.WriteFile(asked, nil, 0o600); err != nil {
			t.Fatal(err)
		}

		w.run(c.headless, append([]string{"FRONT=spy"}, c.env...)...)

		if got := strings.TrimSpace(fileText(t, asked)); got != "--read-launch-config "+w.proj+" "+c.want {
			t.Errorf("%s: the front was asked %q, want --read-launch-config %s %s", c.name, got, w.proj, c.want)
		}
	}
}

// The roles saved with the team come back with the team, for the summary to show and change.
func TestTheSavedRolesAreReadBackWithTheSavedTeam(t *testing.T) {
	w := newQlWorld(t)

	w.writeThroughFront(qlSaveText("personal", "/keys/id_a", "proj_net", "1@dev-team") + "LAST_TEAM_ROLES=\"dev-team=worker\"\n")

	if res := w.run(false, "QUICK_ANSWER=y"); res.roles != "dev-team=worker" {
		t.Errorf("the saved roles are not read back: %q (%+v)", res.roles, res)
	}

	w.writeThroughFront(qlSaveText("personal", "/keys/id_a", "proj_net", "1@dev-team"))

	if res := w.run(false, "QUICK_ANSWER=y"); res.roles != "" {
		t.Errorf("no saved roles: none shown: %q", res.roles)
	}
}

package ccylaunch

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// This is test-ccy-host-time-zone.bash ported to Go (Plan 00165's tests of ccy_host_time_zone, from
// fedora-desktop). The derivation of the host's zone must never quietly produce UTC: an
// unresolvable zone is a refusal, because a wrong zone looks exactly like a right one until two
// clocks are compared. The zone name is interpolated into a `podman run -e` argument, so the
// grammar check and the "the zone exists under zoneinfo" check are the guards.

// zoneinfo is a fake zoneinfo directory, so no case depends on the machine running it.
func zoneinfo(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	for _, zone := range []string{
		"Europe/London", "Europe/Paris", "America/Argentina/Buenos_Aires", "Etc/UTC", "Etc/GMT+1", "UTC",
	} {
		path := filepath.Join(dir, filepath.FromSlash(zone))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

const hostZoneScript = `source "$1"
ccy_host_time_zone "$2" "$3" "$4"`

func hostZone(t *testing.T, timedatectl, localtimeLink, zi string) bashResult {
	t.Helper()

	lib := filepath.Join(launcherDir(t), "lib", "common-pure.bash")

	return runBash(t, hostZoneScript, lib, timedatectl, localtimeLink, zi)
}

func TestTheHostZoneIsPassedThrough(t *testing.T) {
	t.Parallel()

	zi := zoneinfo(t)

	for name, tc := range map[string]struct{ timedatectl, link, want string }{
		"timedatectl's zone is used":                   {"Europe/London", "/usr/share/zoneinfo/Europe/London", "Europe/London"},
		"timedatectl wins over a disagreeing link":     {"Europe/Paris", "/usr/share/zoneinfo/Europe/London", "Europe/Paris"},
		"a three-part zone name is kept":               {"America/Argentina/Buenos_Aires", "", "America/Argentina/Buenos_Aires"},
		"a zone with a plus sign is kept":              {"Etc/GMT+1", "", "Etc/GMT+1"},
		"a host that really is on UTC gets UTC":        {"UTC", "", "UTC"},
		"no timedatectl answer: the absolute link":     {"", "/usr/share/zoneinfo/Europe/London", "Europe/London"},
		"no timedatectl answer: a relative link":       {"", "../usr/share/zoneinfo/Europe/London", "Europe/London"},
		"an invalid timedatectl answer uses the link":  {"n/a", "/usr/share/zoneinfo/Europe/London", "Europe/London"},
		"a timedatectl zone not in zoneinfo uses link": {"Mars/Olympus_Mons", "/usr/share/zoneinfo/Europe/London", "Europe/London"},
	} {
		t.Run(name, func(t *testing.T) {
			got := hostZone(t, tc.timedatectl, tc.link, zi)

			if got.code != 0 || strings.TrimSuffix(got.stdout, "\n") != tc.want {
				t.Errorf("got %q (exit %d, stderr %q), want %q", got.stdout, got.code, got.stderr, tc.want)
			}
		})
	}
}

func TestAnUnresolvableZoneIsRefusedNeverASilentUTC(t *testing.T) {
	t.Parallel()

	zi := zoneinfo(t)

	for name, tc := range map[string]struct{ timedatectl, link string }{
		"neither source gives anything":       {"", ""},
		"a link outside zoneinfo":             {"", "/etc/some-file"},
		"a zone that does not exist anywhere": {"Mars/Olympus_Mons", "/usr/share/zoneinfo/Mars/Olympus_Mons"},
		"a path-climbing name":                {"../passwd", ""},
		"a leading slash":                     {"/Europe/London", ""},
		"a space":                             {"Europe/London x", ""},
		"a shell metacharacter":               {"Europe/London;id", ""},
		"a POSIX TZ string":                   {"GMT0BST,M3.5.0/1,M10.5.0", ""},
		"a newline":                           {"Europe/London\nEurope/Paris", ""},
		"a zoneinfo directory is not a zone":  {"Europe", ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := hostZone(t, tc.timedatectl, tc.link, zi)

			if got.code == 0 {
				t.Errorf("accepted, printing %q", got.stdout)
			}

			if got.stdout != "" {
				t.Errorf("a refusal printed %q on stdout", got.stdout)
			}
		})
	}
}

func TestTheRefusalSaysWhyOnStderr(t *testing.T) {
	t.Parallel()

	got := hostZone(t, "", "", zoneinfo(t))

	if !strings.Contains(got.stderr, "time zone") {
		t.Errorf("the refusal does not explain itself: %q", got.stderr)
	}
}

// The launcher passes TZ from the resolved zone, and nothing else in it sets one, so a project's
// ccy.env export (sourced by the entrypoint after this environment is in place) is what overrides it.
func TestTheLauncherWiresTheHostZoneInAndNothingCompetes(t *testing.T) {
	t.Parallel()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))

	if n := strings.Count(launcher, `-e "TZ=$CCY_HOST_TZ"`); n != 1 {
		t.Errorf("the run argv passes TZ from the resolved host zone %d times, want once", n)
	}

	if n := strings.Count(launcher, `CCY_HOST_TZ="$(ccy_host_time_zone `); n != 1 {
		t.Errorf("the zone is resolved by ccy_host_time_zone %d times, want once", n)
	}

	flag := regexp.MustCompile(`--tz[= ]`)

	for _, line := range strings.Split(launcher, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}

		if flag.MatchString(line) {
			t.Errorf("a --tz flag competes with TZ: %s", line)
		}
	}
}

// An explicit TZ in ccy.env or ccy.env.local wins: the entrypoint's PROJECT-ENV block is run
// against a fake workspace with TZ already set, as the launcher sets it.
func TestAnExplicitTZInTheProjectEnvWins(t *testing.T) {
	t.Parallel()

	entrypoint := fileText(t, filepath.Join(launcherDir(t), "entrypoint.sh"))

	block := between(t, entrypoint, "# >>> PROJECT-ENV\n", "# <<< PROJECT-ENV\n")

	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".claude", "ccy"), 0o750); err != nil {
		t.Fatal(err)
	}

	tzAfter := func() string {
		out := filepath.Join(t.TempDir(), "tz")
		script := "TZ=Europe/London\n" + strings.ReplaceAll(block, "/workspace", ws) + "\nprintf %s \"$TZ\" > \"$1\"\n"

		if got := runBash(t, script, out); got.code != 0 {
			t.Fatalf("the PROJECT-ENV block failed: %q", got.stderr)
		}

		raw, err := rootfs.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}

		return string(raw)
	}

	if err := os.WriteFile(filepath.Join(ws, ".claude", "ccy", "ccy.env"), []byte("export TZ=America/Argentina/Buenos_Aires\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := tzAfter(); got != "America/Argentina/Buenos_Aires" {
		t.Errorf("ccy.env's TZ gave %q, want it to override the launcher's", got)
	}

	if err := os.WriteFile(filepath.Join(ws, ".claude", "ccy", "ccy.env.local"), []byte("export TZ=Europe/Paris\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got := tzAfter(); got != "Europe/Paris" {
		t.Errorf("ccy.env.local's TZ gave %q, want it to override both", got)
	}
}

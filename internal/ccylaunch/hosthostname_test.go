package ccylaunch

import (
	"path/filepath"
	"strings"
	"testing"
)

// hostHostnameOf is ccy_host_hostname of raw as the launcher runs it: the value is read by shells in
// the container, so what the function prints, and refuses, is the whole contract.
func hostHostnameOf(t *testing.T, raw string) bashResult {
	t.Helper()

	lib := filepath.Join(launcherDir(t), "lib", "common-pure.bash")

	return runBash(t, "source \"$1\" || exit 90\nccy_host_hostname \"$2\"\n", lib, raw)
}

// A container's own hostname is its short id, so nothing inside can tell which machine it runs on:
// CCY_HOST_HOSTNAME is derived here. A fully qualified name is reduced to the machine's own label,
// so the value does not depend on how the host's DNS is configured.
// Ports scripts/test-ccy-host-hostname.bash of fedora-desktop.
func TestAHostnameIsReducedToItsMachineLabel(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]string{
		"workbox":                 "workbox",
		"node7":                   "node7",
		"build-box-2":             "build-box-2",
		"workbox.example.com":     "workbox",
		"workbox.":                "workbox",
		"a":                       "a",
		"Mixed-Case":              "Mixed-Case",
		"workbox.example.com.":    "workbox",
		"0leading-digit.example.": "0leading-digit",
	} {
		res := hostHostnameOf(t, raw)

		if res.code != 0 || res.stdout != want+"\n" {
			t.Errorf("%q: got %q (exit %d, %q), want %q", raw, res.stdout, res.code, res.stderr, want)
		}
	}
}

// The value becomes a `podman run -e` argument, so only an RFC 1123 label travels with it; an
// empty value is refused too, because it would look exactly like a launcher too old to set it.
func TestAHostnameThatIsNotALabelIsRefused(t *testing.T) {
	t.Parallel()

	for name, raw := range map[string]string{
		"empty":                    "",
		"only a domain":            ".example.com",
		"whitespace":               "   ",
		"a shell metacharacter":    "box;rm -rf /",
		"a space inside":           "my box",
		"a dollar sign":            "box$USER",
		"a newline":                "box\nevil",
		"a leading hyphen":         "-box",
		"a trailing hyphen":        "box-",
		"an underscore":            "my_box",
		"a command substitution":   "box$(id)",
		"a backtick":               "box`id`",
		"a quote":                  "box'x",
		"a non-ASCII letter":       "bóx",
		"a hyphen as the only one": "-",
	} {
		res := hostHostnameOf(t, raw)

		if res.code == 0 {
			t.Errorf("%s (%q) was accepted as %q", name, raw, res.stdout)
		}

		if res.stdout != "" {
			t.Errorf("%s (%q): a refusal printed %q on stdout, and a caller reading the substitution would trust it", name, raw, res.stdout)
		}
	}
}

func TestARefusalSaysWhyOnStderr(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"", "box;evil"} {
		res := hostHostnameOf(t, raw)

		if res.code == 0 || !strings.Contains(res.stderr, "hostname") {
			t.Errorf("%q: the refusal should say why: exit %d, stderr %q", raw, res.code, res.stderr)
		}
	}
}

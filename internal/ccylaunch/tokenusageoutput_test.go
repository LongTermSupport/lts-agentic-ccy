package ccylaunch

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// stubUsageCurl answers the usage fetch from the token it is handed as a curl config line on stdin,
// as _usage_fetch_one sends it: one run covers a figures row and an unauthorised row. Header lines
// end in CRLF, as a real response's do. No request leaves the machine.
const stubUsageCurl = `#!/usr/bin/env bash
set -euo pipefail
hdr=""
while [ "$#" -gt 0 ]; do
    case "$1" in
        --dump-header) hdr="$2"; shift ;;
    esac
    shift
done
config="$(cat)"
now="$(date +%s)"
case "$config" in
    *placeholder-denied*)
        printf 'HTTP/2 401\r\ncontent-type: application/json\r\n\r\n' >"$hdr"
        printf '401'
        ;;
    *)
        printf 'HTTP/2 200\r\ncontent-type: application/json\r\n' >"$hdr"
        printf 'anthropic-ratelimit-unified-status: allowed\r\n' >>"$hdr"
        printf 'anthropic-ratelimit-unified-5h-utilization: 0.34\r\n' >>"$hdr"
        printf 'anthropic-ratelimit-unified-5h-reset: %s\r\n' "$((now + 14400))" >>"$hdr"
        printf 'anthropic-ratelimit-unified-7d-utilization: 0.08\r\n' >>"$hdr"
        printf 'anthropic-ratelimit-unified-7d-reset: %s\r\n' "$((now + 518400))" >>"$hdr"
        printf 'anthropic-ratelimit-unified-representative-claim: five_hour\r\n\r\n' >>"$hdr"
        printf '200'
        ;;
esac
`

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// displayLines are the lines the menu means to print, colour already stripped.
var displayLines = []*regexp.Regexp{
	regexp.MustCompile(`^$`),
	regexp.MustCompile(`^═+$`),
	regexp.MustCompile(`^(Claude Code Token Selection for YOLO Mode|Available tokens:|  0\) Create new token)$`),
	regexp.MustCompile(`^  u\) Show usage limits \(costs 1 small API call per account\)$`),
	regexp.MustCompile(`^Fetching usage for [0-9]+ account\(s\)\.\.\.$`),
	regexp.MustCompile(`^⚠  Found [0-9]+ expired token\(s\):$`),
	regexp.MustCompile(`^✓ Selected token: .* \(expires: .*\)$`),
	regexp.MustCompile(`^  [0-9]+\) [a-z]+ +expires [0-9]{4}-[0-9]{2}-[0-9]{2}$`),
	regexp.MustCompile(`^  r[0-9]+\) Renew: [a-z]+ \(expired: [0-9]{4}-[0-9]{2}-[0-9]{2}\)$`),
	regexp.MustCompile(`^ {4}[a-z]+ \(expired: [0-9]{4}-[0-9]{2}-[0-9]{2}\)$`),
	regexp.MustCompile(`^ {7}(5-hour|weekly) limit +[█░]+ +(<1|[0-9]+)% +resets in [0-9]+ [a-z]+( +\[API sent [0-9.]+\])?$`),
	regexp.MustCompile(`^ {7}binding limit: .+$`),
	regexp.MustCompile(`^ {7}usage unavailable — .+$`),
}

// strayLines are the lines of text that are not display lines.
func strayLines(text string) []string {
	var stray []string

	for _, line := range strings.Split(ansi.ReplaceAllString(text, ""), "\n") {
		shown := false

		for _, re := range displayLines {
			if re.MatchString(line) {
				shown = true

				break
			}
		}

		if !shown {
			stray = append(stray, line)
		}
	}

	return stray
}

// A classifier loosened until it matches everything would pass every case: it is held against the
// noise a trace prints, first.
func TestTheDisplayClassifierRejectsTraceNoise(t *testing.T) {
	t.Parallel()

	for _, noise := range []string{
		"filename=alpha.2099-01-01.token", "+ local filename", `declare -- token_name="alpha"`, "u5=0.34",
		"[1]+  Done                    ( token=x )",
	} {
		if len(strayLines(noise)) == 0 {
			t.Errorf("the classifier accepted noise: %s", noise)
		}
	}
}

// The usage view (the u key) prints its display lines and nothing else, and stderr stays empty: a
// diagnostic belongs there only behind CCY_USAGE_DEBUG.
func TestTheUsageViewPrintsOnlyItsDisplayLines(t *testing.T) {
	t.Parallel()

	w := newTokenWorld(t)

	bin := filepath.Join(w.root, "bin")
	if err := os.MkdirAll(bin, 0o750); err != nil {
		t.Fatal(err)
	}

	// The picked token's usage gate is not under test: usage left, silently.
	for _, stub := range []struct{ file, body string }{
		{"curl", stubUsageCurl}, {"_ccy-token-usable", "#!/usr/bin/env bash\nexit 0\n"},
	} {
		if err := rootfs.WriteFile(filepath.Join(bin, stub.file), []byte(stub.body), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	pool := w.pool("tokens", "alpha."+day(t, 365)+".token", "gamma."+day(t, -1)+".token")
	if err := rootfs.WriteFile(filepath.Join(pool, "beta."+day(t, 365)+".token"), []byte("placeholder-denied\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	for name, c := range map[string]struct{ env, want string }{
		"figures, an unauthorised token and an expired one": {"", "5-hour limit"},
		"an unauthorised token says why on its own row":     {"", "usage unavailable — this token was not authorised"},
		"CCY_USAGE_DEBUG adds the raw value, nothing else":  {"CCY_USAGE_DEBUG=1", "[API sent 0.34]"},
	} {
		env := []string{"PATH=" + bin + ":" + os.Getenv("PATH")}
		if c.env != "" {
			env = append(env, c.env)
		}

		got := w.run("set -e\nselect_token \"$1\" container\n", "u\n1\n", env, pool)

		plain := ansi.ReplaceAllString(got.stdout, "")

		switch {
		case got.code != 0:
			t.Errorf("%s: select_token exit %d, want 0\n%s%s", name, got.code, plain, got.stderr)
		case !strings.Contains(plain, c.want):
			t.Errorf("%s: never printed %q (the usage view was not drawn):\n%s", name, c.want, plain)
		case !strings.Contains(plain, "Fetching usage for 2 account(s)..."):
			t.Errorf("%s: the fetch was never announced, naming the two usable tokens:\n%s", name, plain)
		case c.env == "" && strings.Contains(plain, "[API sent"):
			t.Errorf("%s: the raw value is shown without CCY_USAGE_DEBUG:\n%s", name, plain)
		case got.stderr != "":
			t.Errorf("%s: wrote to stderr: %q", name, got.stderr)
		default:
			if stray := strayLines(plain); len(stray) != 0 {
				t.Errorf("%s: printed lines that are not part of the display: %q", name, stray)
			}
		}
	}
}

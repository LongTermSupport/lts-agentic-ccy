package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// stubFetchCurl answers the usage fetch by the placeholder it is handed as a curl config line on
// stdin: the renewed placeholder reads 0.77, any other 0.34. No request leaves the machine.
const stubFetchCurl = `#!/usr/bin/env bash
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
figure=0.34
case "$config" in
    *placeholder-denied*)
        printf 'HTTP/2 401\r\ncontent-type: application/json\r\n\r\n' >"$hdr"
        printf '401'
        exit 0
        ;;
esac
case "$config" in *placeholder-renewed*) figure=0.77 ;; esac
printf 'HTTP/2 200\r\ncontent-type: application/json\r\n' >"$hdr"
printf 'anthropic-ratelimit-unified-5h-utilization: %s\r\n' "$figure" >>"$hdr"
printf 'anthropic-ratelimit-unified-5h-reset: %s\r\n' "$((now + 14400))" >>"$hdr"
printf 'anthropic-ratelimit-unified-7d-utilization: 0.08\r\n' >>"$hdr"
printf 'anthropic-ratelimit-unified-7d-reset: %s\r\n' "$((now + 518400))" >>"$hdr"
printf 'anthropic-ratelimit-unified-representative-claim: five_hour\r\n\r\n' >>"$hdr"
printf '200'
`

// The warning a launch with --token NAME prints when NAME has more than one dated file.
func TestTheShadowWarningNamesTheOtherDatedFilesOnly(t *testing.T) {
	t.Parallel()

	w := newTokenWorld(t)
	old, renewal := day(t, -1), day(t, 365)
	pool := w.pool("shadow", "w."+old+".token", "w."+renewal+".token", "w.backup.token", "wx."+renewal+".token")

	warn := func(file string) bashResult {
		return w.run(`token_shadow_warning "$1"`, "", nil, filepath.Join(pool, file))
	}

	res := warn("w." + old + ".token")
	if res.code != 0 {
		t.Errorf("exit %d, want 0", res.code)
	}

	mustSayAll(t, "the warning", res.stderr,
		"Token w has 1 other file(s): w."+renewal+".token",
		"ccy uses the earliest-dated, w."+old+".token")

	for _, not := range []string{"backup", "wx."} {
		if strings.Contains(res.stderr, not) {
			t.Errorf("the warning names %q, an undated file or another name:\n%s", not, res.stderr)
		}
	}

	if res := warn("wx." + renewal + ".token"); res.stdout+res.stderr != "" {
		t.Errorf("a name with one file must warn of nothing: %q", res.stdout+res.stderr)
	}

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	if n := strings.Count(launcher, `token_shadow_warning "$SELECTED_TOKEN"`); n != 1 {
		t.Errorf("the launcher calls the warning %d times where --token NAME picks its file, want 1", n)
	}
}

// writeUsageFixture lays out two files of one name, a refused token and the curl stub.
func writeUsageFixture(t *testing.T, pool, bin, next, later string) {
	t.Helper()

	for _, d := range []string{pool, bin} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	files := map[string]string{"work." + next + ".token": "placeholder-work\n", "work." + later + ".token": "placeholder-renewed\n", "gone." + next + ".token": "placeholder-denied\n"}
	for name, text := range files {
		if err := rootfs.WriteFile(filepath.Join(pool, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := rootfs.WriteFile(filepath.Join(bin, "curl"), []byte(stubFetchCurl), 0o755); err != nil {
		t.Fatal(err)
	}
}

// The menu fetches every valid file at once, so two files of one name race into one entry; whichever
// wins, the entry's file name and figures come from the same fetch.
func TestOneCacheEntryNeverMixesTwoFilesFetches(t *testing.T) {
	t.Parallel()

	w := newTokenWorld(t)
	next, later := day(t, 365), day(t, 500)
	root := filepath.Join(w.root, "two", "ccy")
	pool := filepath.Join(root, "tokens")
	bin := filepath.Join(w.root, "two", "bin")

	writeUsageFixture(t, pool, bin, next, later)

	env := []string{"PATH=" + bin + ":" + os.Getenv("PATH")}
	entry := filepath.Join(root, "usage-cache", "work.result")

	for round := 1; round <= 10; round++ {
		if err := os.RemoveAll(filepath.Dir(entry)); err != nil {
			t.Fatal(err)
		}

		res := w.run(`usage_prime_cache "$1" "$1/work.`+next+`.token" "$1/work.`+later+`.token" "$1/gone.`+next+`.token"`, "", env, pool)
		if res.code != 0 {
			t.Fatalf("round %d: exit %d\n%s", round, res.code, res.stderr)
		}

		lines := strings.Split(fileText(t, entry), "\n")
		if len(lines) < 3 {
			t.Fatalf("round %d: the entry has %d lines, want 4: %q", round, len(lines), lines)
		}

		figure := strings.SplitN(lines[2], "\t", 2)[0]

		switch lines[0] + ":" + figure {
		case "work." + next + ".token:0.34", "work." + later + ".token:0.77":
		default:
			t.Errorf("round %d: the entry mixes two fetches: %q", round, lines)
		}

		if lines[1] != "200" {
			t.Errorf("round %d: status %q, want 200", round, lines[1])
		}

		refused := strings.Split(fileText(t, filepath.Join(filepath.Dir(entry), "gone.result")), "\n")
		if refused[0] != "gone."+next+".token" || refused[1] != "401" {
			t.Errorf("round %d: a refused token's entry is %q, want its file and status 401", round, refused)
		}
	}
}

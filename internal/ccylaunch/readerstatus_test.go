package ccylaunch

import (
	"path/filepath"
	"strings"
	"testing"
)

// The script reads a reader's NUL separated records and its status, then prints both. wait is
// replaced by one that always fails, which is what bash's own wait does when it has lost the
// process substitution: a status read that used it would show here.
const readerStatusScript = `set -e
source "$1"
wait() { return 255; }
reader() {
    eval "$READER"
}
mapfile -d '' -t got < <(ccy_status_begin; reader)
ccy_take_status got rc
printf 'rc=%s n=%s' "$rc" "${#got[@]}"
[ "${#got[@]}" -eq 0 ] || printf ' [%s]' "${got[@]}"
printf '\n'
`

func readWith(t *testing.T, reader string) bashResult {
	t.Helper()

	lib := filepath.Join(launcherDir(t), "lib", "reader-status.bash")

	return runBash(t, "export READER="+shellQuoted(reader)+"\n"+readerStatusScript, lib)
}

func shellQuoted(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}

func TestAReadersStatusArrivesWithItsOutput(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name, reader, want string
	}{
		{"records and success", `printf '%s\0' one 'two words'`, "rc=0 n=2 [one] [two words]"},
		{"no records", `:`, "rc=0 n=0"},
		{"a returned status", `printf '%s\0' one; return 3`, "rc=3 n=1 [one]"},
		{"set -e stops it part way", `printf '%s\0' one; false; printf '%s\0' two`, "rc=1 n=1 [one]"},
		{"an exit", `exit 4`, "rc=4 n=0"},
		{"a failed first stage of a pipeline", `set -o pipefail; false | cat`, "rc=1 n=0"},
		{"an empty last record", `printf '%s\0' one ''`, "rc=0 n=2 [one] []"},
		{"an open last record", `printf 'one\0half'`, "rc=0 n=2 [one] [half]"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			res := readWith(t, c.reader)
			if got := strings.TrimSpace(res.stdout); got != c.want {
				t.Fatalf("got %q, want %q; stderr %q", got, c.want, res.stderr)
			}
		})
	}
}

func TestAReaderThatEndsWithoutAStatusHasFailed(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"killed":                         `printf '%s\0' one; kill -KILL "$BASHPID"`,
		"killed after a number":          `printf '%s\0' 0; kill -KILL "$BASHPID"`,
		"half a record, no trap":         `trap - EXIT; printf half`,
		"killed after a mark of its own": `printf '%s\0' ccy-status:0; kill -KILL "$BASHPID"`,
	}

	for name, reader := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			res := readWith(t, reader)
			if !strings.HasPrefix(res.stdout, "rc=1 ") {
				t.Fatalf("got %q, want rc=1; stderr %q", res.stdout, res.stderr)
			}

			if !strings.Contains(res.stderr, "without a status") {
				t.Fatalf("stderr %q does not say the status is missing", res.stderr)
			}
		})
	}
}

func TestAReaderStoppedByASignalHasNotSucceeded(t *testing.T) {
	t.Parallel()

	res := readWith(t, `printf '%s\0' one; kill -TERM "$BASHPID"; printf '%s\0' two`)
	if strings.HasPrefix(res.stdout, "rc=0 ") {
		t.Fatalf("a reader killed part way reads as success: %q; stderr %q", res.stdout, res.stderr)
	}
}

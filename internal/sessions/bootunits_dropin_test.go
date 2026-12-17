package sessions

import (
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// The drop-in the verb writes is the one the restore reads: a restore run by hand takes the
// passphrase file from it, and its check refuses a file that cannot be used. A drop-in the reader
// could not parse would leave the passphrase check skipped, with nothing said.
func TestTheDropInTheVerbWritesIsTheOneTheRestoreReads(t *testing.T) {
	h := handRunHost(t)
	h.fake.On([]string{"systemctl", "--user"}, execx.Result{})
	file := h.write("home/pp", "fixture phrase")

	exitCodeIs(t, h.run("boot-units", "enable", "--ssh-passphrase-file", file), 0, h)
	h.out.Reset()
	exitCodeIs(t, h.run("restore"), 0, h)

	calls := startedSessions(h)
	if len(calls) != 2 {
		t.Fatalf("%v", h.ran())
	}

	if ccy := strings.Join(calls[1].Args, " "); !strings.Contains(ccy, " "+unlockFileEnv+"="+file+" /launch/ccy ") {
		t.Fatalf("the restore did not take the passphrase file from the drop-in the verb wrote: %s", ccy)
	}
}

// dropInLine writes the restore's drop-in with one Environment= assignment, as written.
func dropInLine(h *harness, assignment string) {
	h.write("home/.config/systemd/user/ccy-sessions-restore.service.d/ssh-unlock.conf",
		"[Service]\nEnvironment="+assignment+"\n")
}

// A drop-in that names a file that cannot be used is refused through the same reader, whichever
// way the unit is quoted.
func TestAQuotedDropInIsReadLikeAnUnquotedOne(t *testing.T) {
	for _, value := range []string{`"` + unlockFileEnv + `=%h/missing"`, unlockFileEnv + `=%h/missing`} {
		h := handRunHost(t)
		dropInLine(h, value)
		exitCodeIs(t, h.run("restore"), 1, h)
		contains(t, value, h.stderr(), "the SSH key passphrase file for session restore is missing: ")
	}
}

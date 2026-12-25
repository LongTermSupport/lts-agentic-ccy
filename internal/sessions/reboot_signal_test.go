package sessions

import (
	"strings"
	"syscall"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// A killed reboot command exited with no status, and printed no reason.
func TestASignalledRebootCommandIsSaidAsKilled(t *testing.T) {
	h := rebootReady(t)
	h.fake.OnFunc([]string{"systemctl", "reboot"}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{}, &execx.ExitError{Name: "systemctl", Code: -1, Signal: syscall.SIGKILL}
	})

	code := h.run("reboot", "--in", "1")

	if said := h.stderr(); code == 0 || !strings.Contains(said, "SIGKILL") || strings.Contains(said, "exited -1") {
		t.Errorf("status %d, said %q", code, said)
	}
}

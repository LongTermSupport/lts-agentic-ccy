package ccylaunch

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// The launcher's own refusal lines, cut from cc, run in a pane of a real tmux server on a private
// socket that stands for ccy's. A command started deeper in a pane ends with 78 before the
// chooser; the pane's own launcher gets to the chooser. The rows rely on tmux running a command
// given as several words directly, with no shell of its own between.
func TestOnlyAPanesOwnLauncherGetsTheTokenChooserInARealTmux(t *testing.T) {
	t.Parallel()

	// An agent's command stands at least one process further down than the launcher.
	deeper := func(_ *testing.T, script string) []string {
		return []string{"bash", "-c", `bash -c 'bash "$0"; :' "$0"; :`, script}
	}

	for _, c := range []struct {
		name            string
		ccySocket       string
		pane            func(t *testing.T, script string) []string
		status, chooser string
	}{
		{"the pane's own launcher", paneSocket, func(_ *testing.T, script string) []string { return []string{"bash", script} }, "0", "shown"},
		// A session's pane runs a shell that starts the launcher, so the pane's direct child
		// counts as its own. Each ":" keeps a shell from replacing itself with its last command.
		{"the launcher the pane's shell starts", paneSocket, func(_ *testing.T, script string) []string {
			return []string{"bash", "-c", `bash "$0"; :`, script}
		}, "0", "shown"},
		{"the launcher a session's trampoline starts", paneSocket, func(t *testing.T, script string) []string {
			t.Helper()

			return sessionPane(t, script)
		}, "0", "shown"},
		{"an agent's command in a session the trampoline started", paneSocket, func(t *testing.T, script string) []string {
			t.Helper()

			// The launcher waits on its agent, and the agent's tool shell is given the one
			// command, which it runs in its own place.
			agent := writeScript(t, script+".agent", "bash -c 'bash "+script+"'\n:\n")

			return sessionPane(t, writeScript(t, script+".launcher", "bash "+agent+"\n:\n"))
		}, "78", ""},
		{"a command started deeper in the pane", paneSocket, deeper, "78", ""},
		{"a command deeper in a pane of another tmux", "not-" + paneSocket, deeper, "0", "shown"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()

			status, chooser := runRefusalInAPane(t, c.ccySocket, c.pane)
			if status != c.status || chooser != c.chooser {
				t.Errorf("status %q and chooser %q, want %q and %q", status, chooser, c.status, c.chooser)
			}
		})
	}
}

// paneSocket names the socket of the tmux server the panes run on.
const paneSocket = "ccy-under-test"

// runRefusalInAPane runs cc's refusal, taking ccySocket for ccy's, in a new pane started by the
// words pane gives for the script. It returns the script's exit status and what stood in for the
// chooser wrote.
func runRefusalInAPane(t *testing.T, ccySocket string, pane func(t *testing.T, script string) []string) (status, chooser string) {
	t.Helper()

	// A socket's path has a short limit, which a test's own temporary directory can pass.
	dir, err := os.MkdirTemp("", "cc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})

	ctx, cancel := context.WithTimeout(t.Context(), testbound.Wait)
	t.Cleanup(cancel)

	tmux := func(ctx context.Context, args ...string) error {
		cmd := exec.CommandContext(ctx, "tmux", append([]string{"-f", "/dev/null", "-L", paneSocket}, args...)...)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "TMUX_TMPDIR=" + dir, "SHELL=/bin/sh"}
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Logf("tmux %s: %s", args[0], out)

			return err
		}

		return nil
	}

	root := modroot.Dir(t)
	script := filepath.Join(dir, "refusal.sh")
	body := strings.Join([]string{
		"set -euo pipefail",
		"trap 'echo $? > " + dir + "/status; tmux wait-for -S ended' EXIT",
		"source " + filepath.Join(root, "files", "var", "local", "claude-yolo", "lib", "tmux-session.bash"),
		"CCY_TMUX_SOCKET=" + ccySocket,
		"print_error() { echo \"$1\" >&2; }",
		refusalLines(t, filepath.Join(root, "files", "var", "local", "claude-code", "cc")),
		"echo shown > " + dir + "/chooser",
	}, "\n") + "\n"
	if err := os.WriteFile(script, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	// The first session keeps the server, and the signal it holds, after the pane under test ends.
	if err := tmux(ctx, "new-session", "-d", "-s", "holder", "sleep", "600"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := tmux(context.WithoutCancel(ctx), "kill-server"); err != nil {
			t.Error(err)
		}
	})

	if err := tmux(ctx, append([]string{"new-session", "-d", "-s", "cc-under-test"}, pane(t, script)...)...); err != nil {
		t.Fatal(err)
	}
	if err := tmux(ctx, "wait-for", "ended"); err != nil {
		t.Fatalf("the pane did not say it had ended: %v", err)
	}

	read := func(name string) string {
		text, err := rootfs.ReadFile(filepath.Join(dir, name))
		if os.IsNotExist(err) {
			return ""
		}
		if err != nil {
			t.Fatal(err)
		}

		return strings.TrimSpace(string(text))
	}

	return read("status"), read("chooser")
}

// sessionPane is the words a session's pane runs: the library's own trampoline, starting the
// script as the session's launcher, as ccy_tmux_start_detached does.
func sessionPane(t *testing.T, script string) []string {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), testbound.Wait)
	defer cancel()

	library := filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-yolo", "lib", "session-registry.bash")
	record := filepath.Join(filepath.Dir(script), "records", "cc-under-test")
	printer := writeScript(t, script+".trampoline", "set -euo pipefail\nsource \"$1\"\nccy_registry_trampoline \"$2\" cc-under-test cc\n")
	cmd := exec.CommandContext(ctx, "bash", printer, library, record)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + filepath.Dir(script)}
	trampoline, err := cmd.Output()
	if err != nil {
		t.Fatalf("the library printed no trampoline: %v", err)
	}

	return []string{"bash", "-c", string(trampoline), "ccy-tmux", "bash", script}
}

// writeScript writes a bash script for a pane to run and returns its path.
func writeScript(t *testing.T, path, body string) string {
	t.Helper()

	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// refusalLines is the launcher's `if` that refuses the chooser, through the `fi` indented as it is.
func refusalLines(t *testing.T, launcher string) string {
	t.Helper()

	lines := strings.Split(fileText(t, launcher), "\n")
	for i, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), `if [[ "${TMUX%%,*}" == */"$CCY_TMUX_SOCKET" ]]`) {
			continue
		}
		end := line[:len(line)-len(strings.TrimLeft(line, " \t"))] + "fi"
		for j := i + 1; j < len(lines); j++ {
			if lines[j] == end {
				return strings.Join(lines[i:j+1], "\n")
			}
		}
	}
	t.Fatalf("%s has no refusal of the token chooser", launcher)

	return ""
}

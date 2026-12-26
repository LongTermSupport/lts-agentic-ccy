package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// Ports the saved-file layer of scripts/test-ccy-teams.bash of fedora-desktop: a token mode that makes
// a token and nothing else, the saved choices across ccy versions, a saved file that does not read,
// and the headless refusal of a key that needs a passphrase.

const keyCheckScript = `. "$1/common-pure.bash"; . "$1/ssh-handling.bash"; . "$1/restart-request.bash"
HEADLESS_MODE="$2"; RESTORE_SSH_PASSPHRASE_FILE=""; shift 2; SSH_KEYS=("$@")
. "$KEY_BLOCK"
echo ok
`

// saveChoices writes the saved choices of the launcher world's project through its front.
func (w *launcherWorld) saveChoices(token, keys, network string, teams ...string) {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, filepath.Join(w.installed, "claude-yolo"), "--write-launch-config", w.project)
	cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
	cmd.Stdin = strings.NewReader(saveText(token, keys, network, teams...))

	if raw, err := cmd.CombinedOutput(); err != nil {
		w.t.Fatalf("the front did not save the launch choices: %v\n%s", err, raw)
	}
}

func (w *launcherWorld) nothingRan() bool {
	w.t.Helper()

	return w.calls() == "none" && !w.sessionToolsUsed()
}

func TestQuickATokenModeMakesATokenAndNothingElse(t *testing.T) {
	t.Parallel()

	w := newLauncherWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	// A token mode with no launch flag went through Quick Launch, which described the saved team's
	// seats (probing its bus) and, on yes, took them. The real launcher, in a checkout with saved
	// choices and a saved team, goes on to the SSH and GitHub step, which the refusing ssh stub ends;
	// nothing of a session may run before it.
	w.saveChoices("personal", "/keys/id_a", "proj_net", "dev1@team-a")

	for _, mode := range [][]string{{"--update-token=work"}, {"--update-token", "work"}, {"--create-token"}} {
		name := "'ccy " + strings.Join(mode, " ") + "'"

		w.ccy(withBus, nil, mode...)
		wantTrue(name+": no Quick Launch summary", !w.says("Quick Launch Available"))

		// The engine's own probes (podman info) log here too; every other line is a team step.
		var steps []string

		for _, line := range strings.Split(fileText(t, w.log), "\n") {
			if line != "" && !strings.HasPrefix(line, "podman ") {
				steps = append(steps, line)
			}
		}

		want("  no team, bus or seat step", "", strings.Join(steps, "|"))
		wantTrue("  the saved choices are not taken", !w.says("/keys/id_a"))
	}

	w.ccy(withBus, nil, "--update-token=work")
	wantTrue("a renewal says so on its first line", w.says("Renewing token work"))

	w.ccy(withBus, nil, "--create-token")
	wantTrue("a creation says so", w.says("Creating a token"))

	first := ""

	for _, line := range strings.Split(w.stderr, "\n") {
		if strings.TrimSpace(line) != "" {
			first = line

			break
		}
	}

	wantTrue("  and it is the first thing said", strings.Contains(first, "Creating a token"))

	for _, mode := range []string{"--update-token=work", "--create-token"} {
		w.ccy(withBus, nil, mode, "--teams", "dev1@team-a")
		w.refused("'ccy "+mode+" --teams'", 64, "start no session")
		wantTrue("  nothing ran: no bus, SSH or engine", w.nothingRan())
	}

	w.ccy(withBus, nil, "--update-token=work", "--create-token")
	w.refused("--update-token with --create-token", 64, "")
	wantTrue("  nothing ran", w.nothingRan())

	w.ccy(withBus, nil, "--update-token")
	w.refused("--update-token with no name: refused, 1, before anything runs", 1, "")
	wantTrue("  and nothing ran", w.nothingRan())
}

// saveAs writes the saved file as another ccy wrote it, through the front: the format line (none when
// empty), the ccy version and hash, and the keys of a format-2 file except omit.
func (w *quickWorld) saveAs(format, version, hash, omit string) {
	w.t.Helper()

	var lines []string

	if format != "" {
		lines = append(lines, format)
	}

	lines = append(lines, `SAVED_CCY_VERSION="`+version+`"`, `SAVED_CCY_HASH="`+hash+`"`,
		`LAST_TOKEN="personal"`, `LAST_SSH_KEYS="/keys/id_a"`, `LAST_NETWORK="proj_net"`, `LAST_TEAMS=""`)

	var kept []string

	for _, line := range lines {
		if omit == "" || !strings.HasPrefix(line, omit+"=") {
			kept = append(kept, line)
		}
	}

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, filepath.Join(w.front, "claude-yolo"), "--write-launch-config", w.proj)
	cmd.Env = w.env()
	cmd.Stdin = strings.NewReader(strings.Join(kept, "\n") + "\n")

	if raw, err := cmd.CombinedOutput(); err != nil {
		w.t.Fatalf("the front did not save the launch choices: %v\n%s", err, raw)
	}
}

func (w *quickWorld) fileLeft() string {
	w.t.Helper()

	if _, err := os.Stat(w.conf()); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "removed"
		}

		w.t.Fatal(err)
	}

	return "kept"
}

// verdict is the part of a quick run's line from its exit code on.
func verdict(line string) string {
	_, rest, found := strings.Cut(line, "rc=")
	if !found {
		return "no exit code in " + line
	}

	return "rc=" + rest
}

func TestQuickAcrossCcyVersionsTheChoicesAreKeptWhileTheFormatIsUnchanged(t *testing.T) {
	t.Parallel()

	w := newQuickWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)
	refused := "rc=1 prompt=no"

	w.saveAs("SAVED_CONFIG_VERSION=2", "3.80.0", "old", "")
	want("another ccy version, same format: the saved choices are taken headless", savedChoices, w.quick(nil, true))
	want("  the file is kept", "kept", w.fileLeft())
	wantTrue("  no version-change discard is announced", !w.said("version changed"))

	w.saveAs("SAVED_CONFIG_VERSION=2", "3.80.0", "old", "")
	wantTrue("another ccy version, same format: interactive still offers them", strings.Contains(w.quick(nil, false), "prompt=yes"))

	w.saveAs("SAVED_CONFIG_VERSION=2", "9.9.9", "other-hash", "")
	want("same version, another hash (an unbumped change): warned, choices kept", savedChoices, w.quick(nil, true))
	wantTrue("  the warning names the developer error", w.said("without version bump"))

	w.saveAs("SAVED_CONFIG_VERSION=3", "9.9.9", "h", "")
	want("another format: not taken, so headless is refused", refused, verdict(w.quick(nil, true)))
	want("  the file is kept, for this launch's own save to replace", "kept", w.fileLeft())
	wantTrue("  the discard names the format", w.said("format"))

	w.saveAs("", "3.80.0", "old", "")
	want("no format line: not taken", refused+" kept", verdict(w.quick(nil, true))+" "+w.fileLeft())

	for _, key := range []string{"LAST_NETWORK", "LAST_TEAMS"} {
		w.saveAs("SAVED_CONFIG_VERSION=2", "3.80.0", "old", key)
		want("a format-2 file missing "+key+": not taken", refused+" kept", verdict(w.quick(nil, true))+" "+w.fileLeft())
		wantTrue("  it names the missing key", w.said(key))
	}

	w.saveAs("SAVED_CONFIG_VERSION=2", "3.80.0", "old", "LAST_TOKEN")
	want("a missing key is not filled from the environment", refused+" kept",
		verdict(w.quick([]string{"LAST_TOKEN=leaked"}, true))+" "+w.fileLeft())
}

func TestQuickASavedFileThatDoesNotReadIsKeptNeverDeletedOnAGuess(t *testing.T) {
	t.Parallel()

	w := newQuickWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)
	refused := "rc=1 prompt=no"
	failing := []string{"QUICK_FRONT_DIR=" + w.failing}

	w.saveAs("SAVED_CONFIG_VERSION=2", "9.9.9", "h", "")
	want("a file the front cannot read: headless is refused, the file is kept", refused+" kept",
		verdict(w.quick(failing, true))+" "+w.fileLeft())
	wantTrue("  the front's cause is shown", w.said("permission denied"))
	wantTrue("  and it says the file is kept", w.said("it is kept"))

	w.saveAs("SAVED_CONFIG_VERSION=2", "9.9.9", "h", "")
	w.quick(failing, false)
	want("  interactive: the prompts are asked again, the file is kept", "yes kept", yesNo(w.said("Reconfiguring"))+" "+w.fileLeft())

	w.saveAs("SAVED_CONFIG_VERSION=2", "9.9.9", "h", "")

	before := fileText(t, w.conf()) + "LAST_LAUNCH_DATE=$(touch pwned)\n"
	if err := rootfs.WriteFile(w.conf(), []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}

	got := verdict(w.quick(nil, true))
	want("a malformed line (once sourced, run): refused, the file kept as it was", refused+" kept same",
		got+" "+w.fileLeft()+" "+map[bool]string{true: "same", false: "changed"}[fileText(t, w.conf()) == before])
	wantTrue("  the line is named, with the path", w.said("line 8") && w.said(".last-launch.conf"))

	_, err := os.Stat(filepath.Join(w.proj, "pwned"))
	wantTrue("  and nothing in it ran", errors.Is(err, os.ErrNotExist))
}

type keyRun struct{ out, errText string }

func TestQuickHeadlessRefusesAKeyThatNeedsAPassphraseBeforeLaunch(t *testing.T) {
	t.Parallel()

	w := newQuickWorld(t)
	want := newWant(t)
	wantTrue := newWantTrue(t)

	launcher := fileText(t, filepath.Join(w.lib, "claude-yolo"))
	marker := "# A headless launch never unlocks an SSH key"
	block := marker + between(t, launcher, marker, "\nfi\n") + "\nfi\n"
	wantTrue("the headless key check was found", strings.Contains(block, "HEADLESS_MODE"))

	blockPath := filepath.Join(w.scratch, "keys.bash")
	scriptPath := filepath.Join(w.scratch, "keys-run.bash")

	for path, text := range map[string]string{blockPath: block, scriptPath: keyCheckScript} {
		if err := rootfs.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	open, locked := filepath.Join(w.scratch, "open_key"), filepath.Join(w.scratch, "locked_key")

	for key, passphrase := range map[string]string{open: "", locked: "example-passphrase"} {
		ctx, cancel := context.WithTimeout(t.Context(), testbound.Wait)
		raw, err := exec.CommandContext(ctx, "ssh-keygen", "-q", "-t", "ed25519", "-N", passphrase, "-C", "t", "-f", key).CombinedOutput()

		cancel()

		if err != nil {
			t.Fatalf("ssh-keygen: %v\n%s", err, raw)
		}
	}

	// keys is the check's output with its exit code, for the given key.
	keys := func(headless, key string) keyRun {
		t.Helper()

		ctx, cancel := context.WithTimeout(t.Context(), testbound.Wait)
		defer cancel()

		cmd := exec.CommandContext(ctx, "bash", scriptPath, filepath.Join(w.lib, "lib"), headless, key)
		cmd.Env = append(os.Environ(), "KEY_BLOCK="+blockPath)

		var out, errOut bytes.Buffer

		cmd.Stdout, cmd.Stderr = &out, &errOut
		code := 0

		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("bash did not run: %v", err)
			}

			code = exit.ExitCode()
		}

		return keyRun{out: out.String() + "rc=" + strconv.Itoa(code), errText: errOut.String()}
	}

	want("headless, a key with no passphrase: accepted", "ok\nrc=0", keys("true", open).out)

	refusal := keys("true", locked)
	want("headless, a key that needs a passphrase: refused", "rc=1", refusal.out)
	wantTrue("  it names ssh-add", strings.Contains(refusal.errText, "ssh-add"))

	want("interactive, the same key: not this check's business", "ok\nrc=0", keys("false", locked).out)
}

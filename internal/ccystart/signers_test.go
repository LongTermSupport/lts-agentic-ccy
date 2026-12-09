package ccystart

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Issue lts-agentic-ccy#109: commits in a ccy container are SSH-signed, but git there could not
// verify them (gpg.ssh.allowedSignersFile was not set), so `git log --show-signature` and %G?
// reported no signature. The start now writes an allowed-signers file from the key the launcher
// named in user.signingkey, and points git at it.

const signerKey = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIHkQ8QJ0b5U1l1bQ4mB2cEiS8mIi1gV0m3wqLZ7b0W0A"

// gitIn runs git against the one gitconfig a test made, so no test reads or writes a real one.
func gitIn(t *testing.T, home string, args ...string) (string, error) {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), "git", append([]string{"config", "--file", filepath.Join(home, ".gitconfig")}, args...)...).CombinedOutput()

	return strings.TrimSpace(string(out)), err
}

// signingHome makes a home directory whose ~/.gitconfig carries the given lines.
func signingHome(t *testing.T, f fixture, gitconfig string) string {
	t.Helper()

	home := filepath.Join(f.dir, "home")
	if err := os.MkdirAll(home, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte(gitconfig), 0o600); err != nil {
		t.Fatal(err)
	}

	return home
}

func signersFile(home string) string {
	return filepath.Join(home, ".config", "ccy", "allowed_signers")
}

func TestTheStartPointsGitAtAnAllowedSignersFileOfTheSigningKey(t *testing.T) {
	f := newFixture(t)
	home := signingHome(t, f, "[user]\n\tsigningkey = key::"+signerKey+"\n")

	got := f.goRun(t, v2(envNoSup, "1", "HOME", home), []string{"claude"})
	if got.code != int(term.ExitOK) {
		t.Fatalf("the start failed: %+v", got)
	}

	text, err := rootfs.ReadFile(signersFile(home))
	if err != nil {
		t.Fatalf("no allowed signers file: %v", err)
	}

	if string(text) != "* "+signerKey+"\n" {
		t.Errorf("allowed signers file is %q", text)
	}

	set, err := gitIn(t, home, "--get", "gpg.ssh.allowedSignersFile")
	if err != nil || set != signersFile(home) {
		t.Errorf("gpg.ssh.allowedSignersFile is %q (%v), want %q", set, err, signersFile(home))
	}
}

func TestTheStartDerivesTheAllowedSignerFromAKeyFile(t *testing.T) {
	f := newFixture(t)
	key := filepath.Join(f.dir, "id_test")

	if out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v: %s", err, out)
	}

	pub, err := rootfs.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}

	fields := strings.Fields(string(pub))
	home := signingHome(t, f, "[user]\n\tsigningkey = "+key+"\n")

	got := f.goRun(t, v2(envNoSup, "1", "HOME", home), []string{"claude"})
	if got.code != int(term.ExitOK) {
		t.Fatalf("the start failed: %+v", got)
	}

	text, err := rootfs.ReadFile(signersFile(home))
	if err != nil {
		t.Fatalf("no allowed signers file: %v", err)
	}

	if string(text) != "* "+fields[0]+" "+fields[1]+"\n" {
		t.Errorf("allowed signers file is %q", text)
	}
}

func TestAStartWithNoSigningKeyWritesNothing(t *testing.T) {
	f := newFixture(t)
	home := signingHome(t, f, "[user]\n\tname = someone\n")

	got := f.goRun(t, v2(envNoSup, "1", "HOME", home), []string{"claude"})
	if got.code != int(term.ExitOK) {
		t.Fatalf("the start failed: %+v", got)
	}

	if _, err := os.Stat(signersFile(home)); err == nil {
		t.Error("an allowed signers file was written with no signing key")
	}

	if set, err := gitIn(t, home, "--get", "gpg.ssh.allowedSignersFile"); err == nil {
		t.Errorf("gpg.ssh.allowedSignersFile was set to %q with no signing key", set)
	}
}

func TestTheAllowedSignersStepIsSafeToRunTwice(t *testing.T) {
	f := newFixture(t)
	home := signingHome(t, f, "[user]\n\tsigningkey = key::"+signerKey+"\n")

	for range 2 {
		if got := f.goRun(t, v2(envNoSup, "1", "HOME", home), []string{"claude"}); got.code != int(term.ExitOK) {
			t.Fatalf("the start failed: %+v", got)
		}
	}

	all, err := gitIn(t, home, "--get-all", "gpg.ssh.allowedSignersFile")
	if err != nil || all != signersFile(home) {
		t.Errorf("gpg.ssh.allowedSignersFile is %q (%v) after two starts", all, err)
	}
}

func TestAKeyFileTheContainerCannotReadSaysSoAndTheStartGoesOn(t *testing.T) {
	f := newFixture(t)
	home := signingHome(t, f, "[user]\n\tsigningkey = "+filepath.Join(f.dir, "no-such-key")+"\n")

	got := f.goRun(t, v2(envNoSup, "1", "HOME", home), []string{"claude"})
	if got.code != int(term.ExitOK) {
		t.Fatalf("the start failed: %+v", got)
	}

	if !strings.Contains(got.stderr, "cannot verify commit signatures") {
		t.Errorf("stderr %q does not say commit signatures cannot be verified", got.stderr)
	}
}

package ccystart

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Issue lts-agentic-ccy#109: a session may sign through an ssh-agent with a key whose file needs a
// passphrase. git must verify those commits too.

const testPassphrase = "a throwaway passphrase"

// lockedKey makes a key file that needs the passphrase, alone as the container mounts it, and
// returns its path and "<type> <blob>".
func lockedKey(t *testing.T, dir, name string) (path, public string) {
	t.Helper()

	path = filepath.Join(dir, name)
	if out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", testPassphrase, "-f", path).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v: %s", err, out)
	}

	line, err := rootfs.ReadFile(path + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path + ".pub"); err != nil {
		t.Fatal(err)
	}
	fields := strings.Fields(string(line))

	return path, fields[0] + " " + fields[1]
}

// agentHolding starts an ssh-agent for the test, adds the key files to it in order and returns its
// socket.
func agentHolding(t *testing.T, keys ...string) string {
	t.Helper()

	dir, err := os.MkdirTemp("", "agent")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})

	sock := filepath.Join(dir, "sock")
	out, err := exec.CommandContext(t.Context(), "ssh-agent", "-s", "-a", sock).Output()
	if err != nil {
		t.Fatalf("ssh-agent: %v", err)
	}

	pid := regexp.MustCompile(`SSH_AGENT_PID=([0-9]+)`).FindSubmatch(out)
	if pid == nil {
		t.Fatal("ssh-agent named no process")
	}
	// The test's context is done by the time cleanups run, so the kill cannot use it.
	agentPid := string(pid[1])
	t.Setenv("SSH_AGENT_PID", agentPid)
	t.Setenv("SSH_AUTH_SOCK", sock)
	ctx := t.Context()
	t.Cleanup(func() {
		kill := exec.CommandContext(context.WithoutCancel(ctx), "ssh-agent", "-k")
		if err := kill.Run(); err != nil {
			t.Errorf("ssh-agent -k: %v", err)
		}
	})

	for i, key := range keys {
		// The agent gets the key from a copy without the passphrase, so nothing is asked.
		locked, err := rootfs.ReadFile(key)
		if err != nil {
			t.Fatal(err)
		}
		open := filepath.Join(dir, "open"+strconv.Itoa(i))
		if err := os.WriteFile(open, locked, 0o600); err != nil {
			t.Fatal(err)
		}
		for _, call := range [][]string{{"ssh-keygen", "-q", "-p", "-P", testPassphrase, "-N", "", "-f", open}, {"ssh-add", "-q", open}} {
			if out, err := exec.CommandContext(t.Context(), call[0], call[1:]...).CombinedOutput(); err != nil {
				t.Fatalf("%s: %v: %s", call[0], err, out)
			}
		}
	}

	return sock
}

// signingWith runs the start in a home that signs with the key file, through the agent.
func signingWith(t *testing.T, f fixture, key, sock string) (home, stderr string) {
	t.Helper()

	home = signingHome(t, f, "[user]\n\tname = t\n\temail = t@example.invalid\n\tsigningkey = "+key+"\n[gpg]\n\tformat = ssh\n")

	got := f.goRun(t, v2(envNoSup, "1", "HOME", home, "SSH_AUTH_SOCK", sock), []string{"claude"})
	if got.code != int(term.ExitOK) {
		t.Fatalf("the start failed: %+v", got)
	}

	return home, got.stderr
}

func TestAnAgentWithoutTheSigningKeyWritesNoSigner(t *testing.T) {
	f := newFixture(t)
	key, _ := lockedKey(t, f.dir, "id_signing")
	other, _ := lockedKey(t, f.dir, "id_other")

	home, stderr := signingWith(t, f, key, agentHolding(t, other))

	if _, err := rootfs.Stat(signersFile(home)); err == nil {
		t.Error("a signer was written from a key that does not sign")
	}
	if !strings.Contains(stderr, "the ssh-agent does not offer this key") {
		t.Errorf("stderr %q does not say the agent does not offer the key", stderr)
	}
}

func TestTheSignerIsTheSigningKeyAmongThoseTheAgentHolds(t *testing.T) {
	f := newFixture(t)
	other, _ := lockedKey(t, f.dir, "id_other")
	key, public := lockedKey(t, f.dir, "id_signing")

	home, _ := signingWith(t, f, key, agentHolding(t, other, key))

	text, err := rootfs.ReadFile(signersFile(home))
	if err != nil {
		t.Fatalf("no allowed signers file: %v", err)
	}
	if string(text) != "* "+public+"\n" {
		t.Error("the signer written is not the signing key")
	}
}

func TestAnAgentThatCannotGiveTheKeyWritesNoSigner(t *testing.T) {
	for _, row := range []struct {
		name string
		sock func(t *testing.T) string
	}{
		{"holds nothing", func(t *testing.T) string {
			t.Helper()

			return agentHolding(t)
		}},
		{"is not there", func(*testing.T) string { return "" }},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := newFixture(t)
			key, _ := lockedKey(t, f.dir, "id_signing")
			sock := row.sock(t)
			t.Setenv("SSH_AUTH_SOCK", sock)

			home, stderr := signingWith(t, f, key, sock)

			if _, err := rootfs.Stat(signersFile(home)); err == nil {
				t.Error("a signer was written though no agent gives the key")
			}
			if !strings.Contains(stderr, "the ssh-agent offers no key") {
				t.Errorf("stderr %q does not say the agent offers no key", stderr)
			}
		})
	}
}

// A key file in the PEM format gives no fingerprint without the passphrase.
func TestALockedPemKeyIsSaidSoAndTheStartGoesOn(t *testing.T) {
	f := newFixture(t)
	key := filepath.Join(f.dir, "id_pem")
	if out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "rsa", "-b", "2048", "-m", "PEM", "-N", testPassphrase, "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v: %s", err, out)
	}
	if err := os.Remove(key + ".pub"); err != nil {
		t.Fatal(err)
	}

	_, stderr := signingWith(t, f, key, agentHolding(t, key))

	if !strings.Contains(stderr, "its fingerprint cannot be read") {
		t.Errorf("stderr %q does not say the fingerprint cannot be read", stderr)
	}
}

func TestASignedCommitVerifiesWithAPassphraseKeyHeldByTheAgent(t *testing.T) {
	f := newFixture(t)
	key, _ := lockedKey(t, f.dir, "id_locked")

	home, stderr := signingWith(t, f, key, agentHolding(t, key))
	if _, err := rootfs.Stat(signersFile(home)); err != nil {
		t.Fatalf("no allowed signers file: %v; stderr: %s", err, stderr)
	}

	repo := filepath.Join(f.dir, "repo")
	git := func(args ...string) string {
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL="+filepath.Join(home, ".gitconfig"), "GIT_CONFIG_SYSTEM=/dev/null")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %q: %v: %s", args, err, out)
		}

		return strings.TrimSpace(string(out))
	}
	git("init", "-q", repo)
	git("-C", repo, "commit", "-q", "-S", "--allow-empty", "-m", "signed")

	if status := git("-C", repo, "log", "-1", "--format=%G?"); status != "G" {
		t.Errorf("git reads the signature as %q, want G", status)
	}
}

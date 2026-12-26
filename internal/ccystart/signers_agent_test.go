package ccystart

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// Issue lts-agentic-ccy#109: a session may sign through an ssh-agent with a key whose file needs a
// passphrase. git must verify those commits too.

const testPassphrase = "a throwaway passphrase"

// agentHolding starts an ssh-agent for the test, adds the key file to it and returns its socket.
func agentHolding(t *testing.T, key string) string {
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

	askpass := filepath.Join(dir, "askpass")
	if err := os.WriteFile(askpass, []byte("#!/bin/sh\necho '"+testPassphrase+"'\n"), 0o700); err != nil {
		t.Fatal(err)
	}

	add := exec.CommandContext(t.Context(), "ssh-add", key)
	add.Env = append(os.Environ(), "SSH_ASKPASS="+askpass, "SSH_ASKPASS_REQUIRE=force")
	if out, err := add.CombinedOutput(); err != nil {
		t.Fatalf("ssh-add: %v: %s", err, out)
	}

	return sock
}

func TestASignedCommitVerifiesWithAPassphraseKeyHeldByTheAgent(t *testing.T) {
	f := newFixture(t)
	key := filepath.Join(f.dir, "id_locked")

	if out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", testPassphrase, "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v: %s", err, out)
	}
	// The container mounts the private key file alone.
	if err := os.Remove(key + ".pub"); err != nil {
		t.Fatal(err)
	}
	sock := agentHolding(t, key)

	home := signingHome(t, f, "[user]\n\tname = t\n\temail = t@example.invalid\n\tsigningkey = "+key+"\n[gpg]\n\tformat = ssh\n")

	got := f.goRun(t, v2(envNoSup, "1", "HOME", home, "SSH_AUTH_SOCK", sock), []string{"claude"})
	if got.code != int(term.ExitOK) {
		t.Fatalf("the start failed: %+v", got)
	}

	if _, err := rootfs.Stat(signersFile(home)); err != nil {
		t.Fatalf("no allowed signers file: %v; stderr: %s", err, got.stderr)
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

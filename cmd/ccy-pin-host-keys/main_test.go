package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/hostkeys"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func noWait(time.Duration) {}

func knownHosts(t *testing.T, home string) string {
	t.Helper()
	root, err := os.OpenRoot(filepath.Join(home, ".ssh"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	}()
	got, err := root.ReadFile("known_hosts")
	if err != nil {
		t.Fatal(err)
	}
	return string(got)
}

// A start with no network at all still leaves a known_hosts that pins GitHub's keys, under the
// github.com name and under the host:port an ssh alias points at (issue 168).
func TestAStartWithNoNetworkStillPinsTheKeysForGitHubAndTheAlias(t *testing.T) {
	home := t.TempDir()
	down := func(context.Context) ([]byte, error) { return nil, errors.New("no route to host") }
	var out, errOut bytes.Buffer

	code := run(env(map[string]string{"HOME": home, "SSH_KNOWN_HOSTS_PINS": "ssh.github.com:443"}), down, noWait, &out, &errOut)

	if code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	got := knownHosts(t, home)
	for _, want := range []string{"github.com " + hostkeys.Published[0], "[ssh.github.com]:443 " + hostkeys.Published[0]} {
		if !strings.Contains(got, want) {
			t.Fatalf("no %q in %q", want, got)
		}
	}
	if !strings.Contains(errOut.String(), "no route to host") || !strings.Contains(errOut.String(), "pinned the keys GitHub publishes") {
		t.Fatalf("the warning does not carry the cause and the fallback: %q", errOut.String())
	}
}

func TestAnAnswerFromGitHubIsPinnedAndSaid(t *testing.T) {
	home := t.TempDir()
	fetched := func(context.Context) ([]byte, error) {
		return []byte(`{"ssh_keys":["ssh-ed25519 AAAA"]}`), nil
	}
	var out, errOut bytes.Buffer

	code := run(env(map[string]string{"HOME": home, "GITHUB_SSH_443": "1"}), fetched, noWait, &out, &errOut)

	if code != term.ExitOK || errOut.String() != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	got := knownHosts(t, home)
	if got != "github.com ssh-ed25519 AAAA\n[ssh.github.com]:443 ssh-ed25519 AAAA\n" {
		t.Fatalf("known_hosts %q", got)
	}
	if !strings.Contains(out.String(), "pinned in known_hosts") || !strings.Contains(out.String(), "ssh.github.com:443") {
		t.Fatalf("stdout %q", out.String())
	}
}

func TestNoHomeIsAFailureNotAGuess(t *testing.T) {
	var out, errOut bytes.Buffer

	code := run(env(nil), nil, noWait, &out, &errOut)

	if code != term.ExitFailure || !strings.Contains(errOut.String(), "HOME") {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
}

func TestAKnownHostsThatCannotBeWrittenIsAFailure(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	fetched := func(context.Context) ([]byte, error) {
		return []byte(`{"ssh_keys":["ssh-ed25519 AAAA"]}`), nil
	}
	var out, errOut bytes.Buffer

	code := run(env(map[string]string{"HOME": blocker}), fetched, noWait, &out, &errOut)

	if code != term.ExitFailure || !strings.Contains(errOut.String(), "ccy-pin-host-keys") {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
}

// A pin that is no host and port is a failure before anything is fetched or written, saying which
// pin, so a typo in the launcher's setting is not a silent no-op.
func TestAPinThatIsNotAHostAndPortStopsTheStartBeforeAnythingIsFetched(t *testing.T) {
	home := t.TempDir()
	fetched := false
	fetch := func(context.Context) ([]byte, error) {
		fetched = true
		return nil, errors.New("not reached")
	}
	var out, errOut bytes.Buffer

	code := run(env(map[string]string{"HOME": home, "SSH_KNOWN_HOSTS_PINS": "good:22 :443"}), fetch, noWait, &out, &errOut)

	if code != term.ExitFailure {
		t.Fatalf("exit %d, stderr %q", code, errOut.String())
	}
	for _, want := range []string{"ccy-pin-host-keys", "SSH_KNOWN_HOSTS_PINS", `":443"`, "empty host"} {
		if !strings.Contains(errOut.String(), want) {
			t.Errorf("stderr %q does not say %q", errOut.String(), want)
		}
	}
	if fetched {
		t.Error("the keys were fetched before the pins were checked")
	}
	if _, err := os.Stat(filepath.Join(home, ".ssh")); err == nil {
		t.Error("a .ssh directory was made")
	}
}

func TestThePinsAreTheSpaceSeparatedWords(t *testing.T) {
	got := pins("a:22  b:443 ")

	if len(got) != 2 || got[0] != "a:22" || got[1] != "b:443" {
		t.Fatalf("pins %q", got)
	}
}

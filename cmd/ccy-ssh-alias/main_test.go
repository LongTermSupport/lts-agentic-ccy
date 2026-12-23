package main

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const sshOut = "user git\nhostname ssh.github.com\nport 443\nidentityfile /keys/a\n"

type world struct {
	fake *execx.Fake
	env  map[string]string
	out  bytes.Buffer
	err  bytes.Buffer
}

func newWorld() *world {
	w := &world{fake: &execx.Fake{}, env: map[string]string{"HOME": "/home/dev"}}
	w.fake.On([]string{"ssh", "-G", "--", "deploy-a"}, execx.Result{Stdout: []byte(sshOut)})
	// What ssh offers a host no stanza names: the account's own default keys, never an alias's.
	w.fake.On([]string{"ssh", "-G", "--", "ccy-no-such-alias.invalid"}, execx.Result{Stdout: []byte("hostname ccy-no-such-alias.invalid\nidentityfile ~/.ssh/dflt_one\n")})
	return w
}

func (w *world) run(args ...string) int {
	return run(args, func(k string) string { return w.env[k] }, w.fake, func(p string) (bool, error) { return p == "/keys/a", nil }, &w.out, &w.err)
}

// answer is the decoded stanza text and the pins of a compose answer.
type answer struct{ text, pins string }

func (w *world) answer(t *testing.T) answer {
	t.Helper()
	b64, pins, found := strings.Cut(strings.TrimSuffix(w.out.String(), "\n"), "\t")
	if !found {
		t.Fatalf("not two tab-separated fields: %q", w.out.String())
	}
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		t.Fatal(err)
	}
	return answer{text: string(raw), pins: pins}
}

func TestKeyPrintsTheAliasKeyAlone(t *testing.T) {
	w := newWorld()
	if code := w.run("key", "deploy-a"); code != 0 || w.out.String() != "/keys/a\n" {
		t.Fatalf("%d %q %q", code, w.out.String(), w.err.String())
	}
}

func TestKeyRefusesWhatTheResolverRefusesAndSaysSoOnStderr(t *testing.T) {
	w := newWorld()
	if code := w.run("key", "-oProxyCommand=x"); code == 0 || w.out.Len() != 0 || !strings.Contains(w.err.String(), "-oProxyCommand=x") {
		t.Fatalf("%d %q %q", code, w.out.String(), w.err.String())
	}
}

func TestComposePrintsTheStanzasAndPinsTabSeparated(t *testing.T) {
	w := newWorld()
	w.env["CCY_SSH_ALIASES"] = "deploy-a"
	if code := w.run("compose", "--keys", "/keys/main", "/keys/a"); code != 0 {
		t.Fatalf("%d %q", code, w.err.String())
	}
	got := w.answer(t)
	if got.pins != "ssh.github.com:443" || !strings.Contains(got.text, "Host deploy-a\n") || !strings.Contains(got.text, "IdentityFile /root/.ssh/key_1\n") {
		t.Fatalf("%+v", got)
	}
}

func TestComposeRefusesTheProjectsOwnAlias(t *testing.T) {
	w := newWorld()
	w.env["CCY_SSH_ALIASES"] = "deploy-a"
	if code := w.run("compose", "--project", "deploy-a", "--keys", "/keys/a"); code == 0 || !strings.Contains(w.err.String(), "deploy-a") {
		t.Fatalf("%d %q", code, w.err.String())
	}
	if w.out.Len() != 0 {
		t.Fatalf("something was printed for a refused launch: %q", w.out.String())
	}
}

func TestComposeNamesTheStagedPathUnderSELinux(t *testing.T) {
	w := newWorld()
	w.env["CCY_SSH_ALIASES"] = "deploy-a"
	if code := w.run("compose", "--selinux", "--keys", "/keys/a"); code != 0 {
		t.Fatalf("%d %q", code, w.err.String())
	}
	if got := w.answer(t); !strings.Contains(got.text, "IdentityFile /root/.ssh/ccy-keys/key_0\n") {
		t.Fatalf("%+v", got)
	}
}

func TestAnUnknownVerbIsRefusedWithTheUsage(t *testing.T) {
	for _, args := range [][]string{nil, {"nope"}, {"key"}, {"key", "a", "b"}, {"compose", "--bogus"}} {
		w := newWorld()
		if code := w.run(args...); code != 64 || !strings.Contains(w.err.String(), "usage") {
			t.Errorf("%v: %d %q", args, code, w.err.String())
		}
	}
}

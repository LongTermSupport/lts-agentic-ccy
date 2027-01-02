package ccylaunch

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

const (
	signingKeyPassphrase = "unit-test-only-passphrase"
	signingAgentPoll     = 20 * time.Millisecond
)

// signingExec runs a program as a process of its own, in its own session so nothing can prompt on a
// terminal, with only the environment given.
func signingExec(t *testing.T, env []string, name string, args ...string) (string, error) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH")}, env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

	out, err := cmd.CombinedOutput()

	return string(out), err
}

func signingMust(t *testing.T, env []string, name string, args ...string) string {
	t.Helper()

	out, err := signingExec(t, env, name, args...)
	if err != nil {
		t.Fatalf("%s %s: %v: %s", name, strings.Join(args, " "), err, out)
	}

	return out
}

// startSigningAgent runs a real ssh-agent for the test and stops it when the test ends. Its socket
// lives in a short directory, because a unix socket path has a small limit.
func startSigningAgent(t *testing.T) string {
	t.Helper()

	dir, err := os.MkdirTemp("", "sg")
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Error(err)
		}
	})

	sock := filepath.Join(dir, "agent.sock")
	cmd := exec.CommandContext(context.WithoutCancel(t.Context()), "ssh-agent", "-D", "-a", sock)

	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		var exit *exec.ExitError

		if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Error(err)
		}

		if err := cmd.Wait(); err != nil && !errors.As(err, &exit) {
			t.Error(err)
		}
	})

	waitForSigningSocket(t, sock)

	return sock
}

// waitForSigningSocket polls for a unix socket a program is about to open.
func waitForSigningSocket(t *testing.T, sock string) {
	t.Helper()

	for polling := testbound.Polling(); polling(); {
		if info, err := os.Stat(sock); err == nil && info.Mode()&os.ModeSocket != 0 {
			return
		}

		time.Sleep(signingAgentPoll)
	}

	t.Fatalf("nothing opened the socket %s", sock)
}

// publicHalf is the "type base64" of a public key line, as ssh-add -L and a key:: literal carry it.
func publicHalf(t *testing.T, line string) string {
	t.Helper()

	fields := strings.Fields(line)
	if len(fields) < 2 {
		t.Fatalf("%q is not a public key line", line)
	}

	return fields[0] + " " + fields[1]
}

// signingGitRunner is git as the container runs it: the gitconfig copy is its only config, the agent
// at sock is its only way to sign, and an askpass that refuses means nothing can prompt.
type signingGitRunner struct {
	t                  *testing.T
	sock, copy, repo   string
	allowedSignersFile string
}

func (g signingGitRunner) run(args ...string) (string, error) {
	g.t.Helper()

	env := []string{
		"HOME=" + filepath.Dir(g.copy), "SSH_AUTH_SOCK=" + g.sock, "SSH_ASKPASS=/bin/false", "SSH_ASKPASS_REQUIRE=force",
		"GIT_CONFIG_GLOBAL=" + g.copy, "GIT_CONFIG_NOSYSTEM=1", "GIT_CEILING_DIRECTORIES=" + filepath.Dir(g.repo),
	}

	return signingExec(g.t, env, "git", append([]string{"-C", g.repo}, args...)...)
}

// verifies is true when git verifies the commit or tag against the test's allowed signers.
func (g signingGitRunner) verifies(verb, rev string) bool {
	g.t.Helper()

	_, err := g.run("-c", "gpg.ssh.allowedSignersFile="+g.allowedSignersFile, verb, rev)

	return err == nil
}

// signingWorld is a real passphrase-protected key as the host's login key is, an agent of the test's
// own that does not hold it yet, and the case whose copy names it as the container would see it.
type signingWorld struct {
	c             *signingCase
	agent, key    string
	signers       string
	askpass       string
	repo          string
	askpassForAdd []string
}

func newSigningWorld(t *testing.T) *signingWorld {
	t.Helper()

	c := newSigningCase(t, "real", "gpg.format=ssh", "user.signingkey="+signingHostKey, "commit.gpgsign=true", "tag.gpgsign=true",
		"user.name=Signer", "user.email=signer@example.com")

	for _, name := range []string{"id", "id.pub"} {
		if err := os.Remove(c.hostKey(name)); err != nil {
			t.Fatal(err)
		}
	}

	w := &signingWorld{c: c, agent: startSigningAgent(t), key: c.hostKey("key_0"), repo: c.path("repo")}
	signingMust(t, nil, "ssh-keygen", "-q", "-t", "ed25519", "-N", signingKeyPassphrase, "-C", "signer@example.com", "-f", w.key)

	w.askpass = c.path("askpass")
	signingWrite(t, w.askpass, "#!/bin/sh\necho "+signingKeyPassphrase+"\n", 0o700)
	w.askpassForAdd = []string{"SSH_AUTH_SOCK=" + w.agent, "SSH_ASKPASS=" + w.askpass, "SSH_ASKPASS_REQUIRE=force"}

	pub := fileText(t, w.key+".pub")
	w.signers = c.path("allowed_signers")
	signingWrite(t, w.signers, "signer@example.com namespaces=\"git\" "+publicHalf(t, pub)+"\n", 0o600)

	return w
}

func (w *signingWorld) git(c *signingCase, repo string) signingGitRunner {
	return signingGitRunner{t: w.c.t, sock: w.agent, copy: filepath.Join(c.stage, "gitconfig"), repo: repo, allowedSignersFile: w.signers}
}

// A real passphrase-protected key, loaded into an agent of the test's own, signs a real commit and
// a real tag through nothing but the gitconfig copy: with the key not in the agent the commit fails
// rather than prompting, and once it is loaded both verify against the key. The case passes the host
// path as the in-container path, as the container names the mounted file.
func TestAPassphraseKeySignsCommitsAndTagsThroughTheAgentTheCopyNames(t *testing.T) {
	t.Parallel()

	w := newSigningWorld(t)

	run := w.c.configure(signingCall{primary: w.key, inContainer: w.key, forwarded: "0", realSock: w.agent})
	checkSigningAccepted(t, "a real key", run)

	signingGit(t, "init", "-q", w.repo)

	git := w.git(w.c, w.repo)

	if out, err := git.run("commit", "-q", "--allow-empty", "-m", "the agent is empty"); err == nil {
		t.Errorf("a commit was signed with the key not in the agent: %s", out)
	}

	signingMust(t, w.askpassForAdd, "ssh-add", "-q", w.key)

	if out, err := git.run("commit", "-q", "--allow-empty", "-m", "signed through the agent"); err != nil || !git.verifies("verify-commit", "HEAD") {
		t.Errorf("a plain commit through the copy is not signed by the key, or does not verify: %v: %s", err, out)
	}

	if out, err := git.run("tag", "-m", "signed tag", "v1"); err != nil || !git.verifies("verify-tag", "v1") {
		t.Errorf("a plain annotated tag through the copy is not signed by the key, or does not verify: %v: %s", err, out)
	}
}

// A session with only the forwarded agent carries the public half of the key git on the host picks
// as a key:: literal, and the agent signs with it; and the launcher mounts only the private key, so
// with no .pub beside it a commit still signs through the agent.
func TestAForwardedAgentSignsThroughAKeyLiteralAndAKeyFileAlone(t *testing.T) {
	t.Parallel()

	w := newSigningWorld(t)
	signingMust(t, w.askpassForAdd, "ssh-add", "-q", w.key)

	signingGit(t, "init", "-q", w.repo)

	if run := w.c.configure(signingCall{primary: w.key, inContainer: w.key, forwarded: "0", realSock: w.agent}); run.code != 0 {
		t.Fatalf("the key-file case is refused: %s", run.out)
	}

	forwarded := newSigningCase(t, "real-forwarded", "gpg.format=ssh", "user.signingkey="+w.key, "commit.gpgsign=true",
		"user.name=Signer", "user.email=signer@example.com")
	run := forwarded.configure(signingCall{primary: "@agent", forwarded: "1", realSock: w.agent})

	if want := "key::" + publicHalf(t, fileText(t, w.key+".pub")); run.code != 0 || forwarded.signingKey() != want {
		t.Errorf("the real agent holds the key, and the copy should name its public half: exit %d, %q, want %q: %s",
			run.code, forwarded.signingKey(), want, run.out)
	}

	forwardedRepo := forwarded.path("repo")
	signingGit(t, "init", "-q", forwardedRepo)

	git := w.git(forwarded, forwardedRepo)
	if out, err := git.run("commit", "-q", "--allow-empty", "-m", "signed by the forwarded agent"); err != nil || !git.verifies("verify-commit", "HEAD") {
		t.Errorf("a commit through the literal is not signed by the agent's key, or does not verify: %v: %s", err, out)
	}

	if err := os.Remove(w.key + ".pub"); err != nil {
		t.Fatal(err)
	}

	alone := w.git(w.c, w.repo)
	if out, err := alone.run("commit", "-q", "--allow-empty", "-m", "no .pub beside the key"); err != nil || !alone.verifies("verify-commit", "HEAD") {
		t.Errorf("with no .pub beside the key, a commit is not signed through the agent, or does not verify: %v: %s", err, out)
	}
}

// oneKeyAgentScript runs ccy's one-key agent as the launcher does, in a bash process of its own,
// because the agent ends with the process that started it: it forwards a passphrase key the user's
// agent holds, and nothing else the agent holds. Every fact it finds is printed as name=value, and
// what it said goes to files.
const oneKeyAgentScript = `source "$1" || exit 90
source "$2" || exit 91
unset GIT_CONFIG_COUNT GIT_CONFIG_PARAMETERS
export SSH_AUTH_SOCK=$3 GIT_CONFIG_NOSYSTEM=1
key0=$4 other=$5 signers=$6 out=$7
rfhome=$8 rfstage=$9 rfproject=${10} rfrepo=${11} ohome=${12} ostage=${13} oproject=${14}
real_cfg() {
	HOME=$1 GIT_CONFIG_GLOBAL=$1/.gitconfig configure_git_signing "${@:2}"
}
offered() { SSH_AUTH_SOCK=$1 ssh-add -L 2>&1 | cut -d' ' -f1,2 | tr '\n' ' '; }

SSH_KEYS=("$key0")
ccy_agent_filter_start >"$out/filter.out" 2>&1
echo "start_rc=$?"
echo "forwarded=${CCY_AGENT_FILTER_KEYS[*]}"
if [ -S "$CCY_AGENT_FILTER_SOCK" ]; then echo "sock=yes"; else echo "sock=no"; fi
echo "offered=$(offered "$CCY_AGENT_FILTER_SOCK")"

real_cfg "$rfhome" "$rfstage/gitconfig" "$rfproject" "$key0" "" 1 "$CCY_AGENT_FILTER_SOCK" >"$out/cfg.out" 2>&1
echo "cfg_rc=$?"
SSH_AUTH_SOCK=$CCY_AGENT_FILTER_SOCK SSH_ASKPASS=/bin/false SSH_ASKPASS_REQUIRE=force GIT_CONFIG_GLOBAL=$rfstage/gitconfig \
	setsid git -C "$rfrepo" commit -q --allow-empty -m "signed through the one-key agent" </dev/null
echo "commit_rc=$?"
GIT_CONFIG_GLOBAL=$rfstage/gitconfig git -C "$rfrepo" -c gpg.ssh.allowedSignersFile="$signers" verify-commit HEAD >/dev/null 2>&1
echo "verify_rc=$?"

real_cfg "$ohome" "$ostage/gitconfig" "$oproject" "$other" "" 1 "$CCY_AGENT_FILTER_SOCK" >"$out/other.out" 2>&1
echo "other_rc=$?"

pid=$CCY_AGENT_FILTER_PID dir=$CCY_AGENT_FILTER_DIR
ccy_agent_filter_stop
if [ ! -e "$dir" ] && [ ! -d "/proc/$pid" ] && [ ${#CCY_AGENT_FILTER_KEYS[@]} -eq 0 ]; then echo "stopped=yes"; else echo "stopped=no"; fi

SSH_KEYS=("$other")
ccy_agent_filter_start >"$out/nopass.out" 2>&1
if [ -z "$CCY_AGENT_FILTER_PID" ] && [ ! -s "$out/nopass.out" ]; then echo "nopass=none"; else echo "nopass=started"; ccy_agent_filter_stop; fi

SSH_KEYS=("$key0" "$other")
ccy_agent_filter_start >"$out/mixed.out" 2>&1
echo "mixed_rc=$?"
echo "mixed_forwarded=${CCY_AGENT_FILTER_KEYS[*]}"
echo "mixed_offered=$(offered "${CCY_AGENT_FILTER_SOCK:-none}")"
ccy_agent_filter_stop
`

// oneKeyRun is what the one-key agent script found: the facts it printed, and where what the
// launcher said was written.
type oneKeyRun struct {
	t                           *testing.T
	facts                       map[string]string
	out, key, other, realPublic string
	filtered                    *signingCase
}

func (r oneKeyRun) said(name string) string {
	r.t.Helper()

	return fileText(r.t, filepath.Join(r.out, name))
}

func (r oneKeyRun) checkItStartsAndOffersOnlyTheHeldKey() {
	r.t.Helper()

	if r.facts["start_rc"] != "0" || r.facts["forwarded"] != r.key || r.facts["sock"] != "yes" {
		r.t.Errorf("the one-key agent should start for the key the agent holds: %v: %s", r.facts, r.said("filter.out"))
	}

	if !strings.Contains(r.said("filter.out"), "key_0 needs a passphrase and your ssh-agent holds it: forwarding that one key") {
		r.t.Errorf("the launch should say so, in one line: %q", r.said("filter.out"))
	}

	if r.facts["offered"] != r.realPublic {
		r.t.Errorf("through it the agent should list that key alone, not the other one it holds: got %q, want %q", r.facts["offered"], r.realPublic)
	}
}

func (r oneKeyRun) checkTheCopyNamesItAndACommitSigns() {
	r.t.Helper()

	if want := "key::" + r.realPublic; r.facts["cfg_rc"] != "0" || r.filtered.signingKey() != want {
		r.t.Errorf("the copy should name the forwarded key's public half: rc %s, %q, want %q: %s",
			r.facts["cfg_rc"], r.filtered.signingKey(), want, r.said("cfg.out"))
	}

	if !strings.Contains(r.said("cfg.out"), "Commit signing: key_0, the session's SSH identity, from your ssh-agent") {
		r.t.Errorf("the launch should name the key and where it signs: %s", r.said("cfg.out"))
	}

	if r.facts["commit_rc"] != "0" || r.facts["verify_rc"] != "0" {
		r.t.Errorf("a commit should be signed through the one-key agent, and verify: %v", r.facts)
	}
}

func (r oneKeyRun) checkRefusalStopAndTheKeysWithoutPassphrase() {
	r.t.Helper()

	other := r.said("other.out")
	if r.facts["other_rc"] == "0" || !strings.Contains(other, "one-key agent does not offer other-key") || !strings.Contains(other, "ssh-add "+r.other) {
		r.t.Errorf("a key the one-key agent does not offer should refuse, saying to ssh-add it: rc %s: %s", r.facts["other_rc"], other)
	}

	if r.facts["stopped"] != "yes" {
		r.t.Errorf("stopping it should end the process and remove its directory: %v", r.facts)
	}

	if r.facts["nopass"] != "none" {
		r.t.Errorf("a key with no passphrase should be mounted as before, with no one-key agent: %v: %s", r.facts, r.said("nopass.out"))
	}

	if r.facts["mixed_rc"] != "0" || r.facts["mixed_forwarded"] != r.key || r.facts["mixed_offered"] != r.realPublic {
		r.t.Errorf("beside a passphrase-less key, the held passphrase key should be forwarded alone: %v: %s", r.facts, r.said("mixed.out"))
	}
}

// A passphrase key the user's agent holds is forwarded alone through ccy's one-key agent: the
// agent also holds a second key, which stays out; the copy then names the public half the one-key
// agent offers, and a commit signs through it; a key it does not offer refuses, saying to ssh-add
// it; stopping it ends the process and removes its directory; a key with no passphrase is mounted
// as before with no one-key agent; and beside one, the held passphrase key is still forwarded alone.
func TestAPassphraseKeyTheAgentHoldsIsForwardedAloneThroughTheOneKeyAgent(t *testing.T) {
	t.Parallel()

	w := newSigningWorld(t)
	signingMust(t, w.askpassForAdd, "ssh-add", "-q", w.key)

	other := w.c.path("other-key")
	signingMust(t, nil, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "other", "-f", other)
	signingMust(t, []string{"SSH_AUTH_SOCK=" + w.agent}, "ssh-add", "-q", other)

	if err := os.Remove(w.key + ".pub"); err != nil {
		t.Fatal(err)
	}

	realPublic := publicHalf(t, signingMust(t, []string{"SSH_ASKPASS=" + w.askpass, "SSH_ASKPASS_REQUIRE=force"}, "ssh-keygen", "-y", "-f", w.key))

	filtered := newSigningCase(t, "real-filtered", "gpg.format=ssh", "user.signingkey="+signingHostKey, "commit.gpgsign=true",
		"user.name=Signer", "user.email=signer@example.com")
	refused := newSigningCase(t, "real-filtered-other", "gpg.format=ssh", "user.signingkey="+signingHostKey, "commit.gpgsign=true")
	filteredRepo := filtered.path("repo")
	signingGit(t, "init", "-q", filteredRepo)

	pure, ssh := signingLibs(t)
	out := w.c.path("filter-out")

	if err := os.MkdirAll(out, 0o750); err != nil {
		t.Fatal(err)
	}

	res := runBash(t, oneKeyAgentScript, pure, ssh, w.agent, w.key, other, w.signers, out,
		filtered.home, filtered.stage, filtered.project, filteredRepo, refused.home, refused.stage, refused.project)
	if res.code != 0 {
		t.Fatalf("the script ended with %d: %s%s", res.code, res.stdout, res.stderr)
	}

	facts := map[string]string{}

	for line := range strings.SplitSeq(res.stdout, "\n") {
		if name, value, found := strings.Cut(line, "="); found {
			facts[name] = strings.TrimSpace(value)
		}
	}

	run := oneKeyRun{t: t, facts: facts, out: out, key: w.key, other: other, realPublic: realPublic, filtered: filtered}
	run.checkItStartsAndOffersOnlyTheHeldKey()
	run.checkTheCopyNamesItAndACommitSigns()
	run.checkRefusalStopAndTheKeysWithoutPassphrase()
}

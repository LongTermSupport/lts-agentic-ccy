package ccylaunch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Placeholder keys: two public halves the stub agent can hold, and the path the launcher mounts a
// key-file identity at in the container.
const (
	signingInContainer = "/root/.ssh/key_0"
	signingKeyA        = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAAAA"
	signingKeyB        = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIBBBB"
	// The host's own value, written as the play writes it, with a literal tilde.
	signingHostKey = "~/.ssh/id"
)

var signingOn = []string{"gpg.format=ssh", "user.signingkey=" + signingHostKey, "commit.gpgsign=true", "tag.gpgsign=true"}

// configureSigning is configure_git_signing as the launcher calls it, for the case's host user: the
// case's ~/.gitconfig and nothing else, and a stub ssh-add standing in for the forwarded agent. The
// primary identity "@agent" is the library's agent sentinel.
const configureSigning = `source "$1" || exit 90
source "$2" || exit 91
home=$3 stage=$4 project=$5 primary=$6 forwarded=$7 stubbin=$8
override=${11} realsock=${12} filtersock=${13}
export STUB_AGENT_KEYS=$9 GIT_CEILING_DIRECTORIES
[ "$primary" = "@agent" ] && primary=$SSH_AGENT_SENTINEL
in_container=""
if [ -n "$primary" ] && [ "$primary" != "$SSH_AGENT_SENTINEL" ]; then in_container=/root/.ssh/key_0; fi
if [ -n "$override" ]; then in_container=$override; fi
stubpath=$stubbin:
if [ -n "$realsock" ]; then export SSH_AUTH_SOCK=$realsock; stubpath=""; fi
HOME=$home GIT_CONFIG_GLOBAL=$home/.gitconfig GIT_CONFIG_NOSYSTEM=1 PATH=$stubpath$PATH \
	configure_git_signing "$stage/gitconfig" "$project" "$primary" "$in_container" "$forwarded" "$filtersock" 2>&1
`

// signingCase is one fake host user: a login key, a ~/.gitconfig written from the settings given,
// a project directory, and a stage directory holding a copy of that ~/.gitconfig as the launcher
// makes it.
type signingCase struct {
	t                          *testing.T
	root, home, stage, project string
	stubBin                    string
}

// signingRun is what configure_git_signing printed, errors included, and how it ended.
type signingRun struct {
	out  string
	code int
}

type signingCall struct {
	primary, forwarded, project string
	agentKeys                   string
	// stubExit is what the stub ssh-add exits with.
	stubExit string
	// extraEnv is shell text run before the call, to put something in the environment.
	extraEnv string
	// inContainer overrides where the key-file identity is mounted in the container; realSock
	// replaces the stub ssh-add with the real one talking to that agent; filterSock is the one-key
	// agent's socket.
	inContainer, realSock, filterSock string
}

// signingLibs are the launcher's own libraries. They are read here so the test cache sees them as
// inputs: the tests run bash, which the cache cannot follow, and a change to a library must not
// replay a stale pass.
func signingLibs(t *testing.T) (pure, ssh string) {
	t.Helper()

	lib := filepath.Join(launcherDir(t), "lib")
	pure, ssh = filepath.Join(lib, "common-pure.bash"), filepath.Join(lib, "ssh-handling.bash")

	for _, path := range []string{pure, ssh, filepath.Join(lib, "ssh_agent_filter.py")} {
		if fileText(t, path) == "" {
			t.Fatalf("%s is empty", path)
		}
	}

	return pure, ssh
}

func signingSetting(t *testing.T, line string) (key, value string) {
	t.Helper()

	key, value, found := strings.Cut(line, "=")
	if !found {
		t.Fatalf("the setting %q has no =", line)
	}

	return key, value
}

func signingWrite(t *testing.T, path, text string, mode os.FileMode) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(path, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

func signingAppend(t *testing.T, path, text string) {
	t.Helper()

	raw, err := rootfs.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	signingWrite(t, path, string(raw)+text, 0o600)
}

func signingGit(t *testing.T, args ...string) {
	t.Helper()

	if out, err := exec.CommandContext(t.Context(), "git", args...).CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
	}
}

// newSigningCase builds a case under its own directory. The stub ssh-add prints STUB_AGENT_KEYS and
// exits STUB_AGENT_RC.
func newSigningCase(t *testing.T, name string, settings ...string) *signingCase {
	t.Helper()

	root := filepath.Join(t.TempDir(), name)
	c := &signingCase{
		t: t, root: root, home: filepath.Join(root, "home"), stage: filepath.Join(root, "stage"),
		project: filepath.Join(root, "project"), stubBin: filepath.Join(root, "bin"),
	}

	for _, dir := range []string{filepath.Join(c.home, ".ssh"), c.stage, c.project, c.stubBin} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	signingWrite(t, filepath.Join(c.stubBin, "ssh-add"),
		"#!/usr/bin/env bash\nprintf '%s' \"${STUB_AGENT_KEYS:-}\"\nexit \"${STUB_AGENT_RC:-0}\"\n", 0o700)
	signingWrite(t, filepath.Join(c.home, ".ssh", "id"), "PRIVATE-KEY-BYTES-"+name+"\n", 0o600)
	signingWrite(t, filepath.Join(c.home, ".ssh", "id.pub"), signingKeyA+" "+name+"\n", 0o600)
	signingWrite(t, filepath.Join(c.home, ".gitconfig"), "", 0o600)

	for _, line := range settings {
		key, value := signingSetting(t, line)
		signingGit(t, "config", "--file", filepath.Join(c.home, ".gitconfig"), key, value)
	}

	c.refreshCopy()

	return c
}

// refreshCopy makes the stage copy of ~/.gitconfig again, as the launcher does at each launch.
func (c *signingCase) refreshCopy() {
	c.t.Helper()

	raw, err := rootfs.ReadFile(filepath.Join(c.home, ".gitconfig"))
	if err != nil {
		c.t.Fatal(err)
	}

	signingWrite(c.t, filepath.Join(c.stage, "gitconfig"), string(raw), 0o600)
}

func (c *signingCase) path(parts ...string) string {
	return filepath.Join(append([]string{c.root}, parts...)...)
}

func (c *signingCase) hostKey(name string) string { return filepath.Join(c.home, ".ssh", name) }

func (c *signingCase) copyText() string {
	c.t.Helper()

	raw, err := rootfs.ReadFile(filepath.Join(c.stage, "gitconfig"))
	if err != nil {
		c.t.Fatal(err)
	}

	return string(raw)
}

// configure runs configure_git_signing; the library paths are the launcher's own.
func (c *signingCase) configure(call signingCall) signingRun {
	c.t.Helper()

	project := call.project
	if project == "" {
		project = c.project
	}

	stubExit := call.stubExit
	if stubExit == "" {
		stubExit = "0"
	}

	pure, ssh := signingLibs(c.t)
	res := runBash(c.t, "export STUB_AGENT_RC="+stubExit+"\nGIT_CEILING_DIRECTORIES="+filepath.Dir(c.root)+"\n"+
		"unset GIT_CONFIG_COUNT GIT_CONFIG_PARAMETERS\n"+call.extraEnv+"\n"+configureSigning,
		pure, ssh, c.home, c.stage, project, call.primary, call.forwarded, c.stubBin, call.agentKeys, c.hostKey("id"),
		call.inContainer, call.realSock, call.filterSock)

	return signingRun{out: res.stdout + res.stderr, code: res.code}
}

// signingKey is the key the copy names, the container's global config: its last user.signingkey.
func (c *signingCase) signingKey() string {
	c.t.Helper()

	return strings.TrimSpace(runBash(c.t, "git config --file \"$1\" --get user.signingkey\n",
		filepath.Join(c.stage, "gitconfig")).stdout)
}

// copySetting is a boolean setting of the copy as git reads it.
func (c *signingCase) copySetting(name string) string {
	c.t.Helper()

	return strings.TrimSpace(runBash(c.t, "git config --file \"$1\" --type=bool --get \"$2\"\n",
		filepath.Join(c.stage, "gitconfig"), name).stdout)
}

// stagedNothing is true when nothing but the gitconfig copy is in the stage directory: no key file
// is copied in for signing.
func (c *signingCase) stagedNothing() bool {
	c.t.Helper()

	entries, err := os.ReadDir(c.stage)
	if err != nil {
		c.t.Fatal(err)
	}

	for _, entry := range entries {
		if entry.Name() != "gitconfig" {
			return false
		}
	}

	return true
}

// makeProject turns the case's project into a repository with these local settings.
func (c *signingCase) makeProject(settings ...string) {
	c.t.Helper()

	signingGit(c.t, "init", "-q", c.project)

	for _, line := range settings {
		key, value := signingSetting(c.t, line)
		signingGit(c.t, "-C", c.project, "config", "--local", key, value)
	}
}

func checkSigningAccepted(t *testing.T, label string, run signingRun) {
	t.Helper()

	if run.code != 0 {
		t.Errorf("%s: refused (exit %d): %s", label, run.code, run.out)
	}
}

func checkSigningRefused(t *testing.T, label string, run signingRun) {
	t.Helper()

	if run.code == 0 {
		t.Errorf("%s: accepted: %s", label, run.out)
	}
}

// checkSigningSays expects every part in the output, in the order given.
func checkSigningSays(t *testing.T, label string, run signingRun, want ...string) {
	t.Helper()

	at := 0

	for _, part := range want {
		found := strings.Index(run.out[at:], part)
		if found < 0 {
			t.Errorf("%s: the output has no %q after offset %d: %s", label, part, at, run.out)

			return
		}

		at += found + len(part)
	}
}

// The host signs every commit and tag with a login key through the agent that holds it unlocked,
// and ccy copies ~/.gitconfig into the container, so the copy names host paths the container cannot
// see. A session whose primary identity is a key file signs with that key, through the container's
// own agent or the forwarded one.
// Ports scripts/test-ccy-git-signing.bash of fedora-desktop.
func TestAKeyFileIdentitySignsWithTheMountedKey(t *testing.T) {
	t.Parallel()

	c := newSigningCase(t, "key-file", signingOn...)
	run := c.configure(signingCall{primary: c.hostKey("github_work")})

	checkSigningAccepted(t, "a key-file identity", run)

	if got := c.signingKey(); got != signingInContainer {
		t.Errorf("the copy names %q, not %s", got, signingInContainer)
	}

	if !c.stagedNothing() {
		t.Errorf("a key file was staged beside the copy")
	}

	checkSigningSays(t, "the launch names the key", run, "Commit signing: github_work, the session's SSH identity")

	if got := c.copySetting("commit.gpgsign"); got != "true" {
		t.Errorf("commit.gpgsign was changed to %q", got)
	}
}

// A key the project's own config names is the project's to change, and the container can write it,
// so a key-file identity signs with the session's key whatever the project says.
func TestAKeyFileIdentityIgnoresAKeyTheProjectNames(t *testing.T) {
	t.Parallel()

	c := newSigningCase(t, "key-file-planted", signingOn...)
	signingGit(t, "init", "-q", c.project)
	signingGit(t, "-C", c.project, "config", "user.signingkey", c.hostKey("id"))

	run := c.configure(signingCall{primary: c.hostKey("github_work")})

	if run.code != 0 || c.signingKey() != signingInContainer {
		t.Errorf("exit %d, the copy names %q: %s", run.code, c.signingKey(), run.out)
	}
}

// With the agent forwarded as well, it must hold the key-file identity's public half, or every
// commit in the container would fail: a launch where it does not is refused, saying how to load it.
func TestAForwardedAgentMustHoldAKeyFileIdentity(t *testing.T) {
	t.Parallel()

	held := newSigningCase(t, "key-file-forwarded", signingOn...)
	signingWrite(t, held.hostKey("github_work.pub"), signingKeyB+" work\n", 0o600)

	run := held.configure(signingCall{primary: held.hostKey("github_work"), forwarded: "1", agentKeys: signingKeyB + " someone\n"})
	if run.code != 0 || held.signingKey() != signingInContainer {
		t.Errorf("an agent that holds it: exit %d, the copy names %q: %s", run.code, held.signingKey(), run.out)
	}

	missing := newSigningCase(t, "key-file-forwarded-missing", signingOn...)
	signingWrite(t, missing.hostKey("github_work.pub"), signingKeyB+" work\n", 0o600)

	run = missing.configure(signingCall{primary: missing.hostKey("github_work"), forwarded: "1", agentKeys: signingKeyA + " other\n"})

	checkSigningRefused(t, "an agent that does not hold it", run)

	if !missing.stagedNothing() {
		t.Errorf("a refusal staged a file")
	}

	checkSigningSays(t, "the refusal says how to load it", run, "ssh-add "+missing.hostKey("github_work"))
}

// A session with a forwarded agent only signs with the key git on the host picks for the project,
// passed in as its public half, which the agent must hold: an account's key for a repository whose
// remote is that account's host alias, the machine key for a plain github.com one.
func TestAForwardedAgentOnlySignsWithTheKeyGitPicksForTheProject(t *testing.T) {
	t.Parallel()

	c := newSigningCase(t, "agent-only", signingOn...)
	signingWrite(t, c.hostKey("github_work.pub"), signingKeyB+" work\n", 0o600)
	signingWrite(t, c.path("home", ".config", "git", "work.gitconfig"),
		"[user]\n\tsigningkey = "+c.hostKey("github_work")+"\n", 0o600)
	signingAppend(t, filepath.Join(c.home, ".gitconfig"),
		"[includeIf \"hasconfig:remote.*.url:git@github.com-work:*/**\"]\n\tpath = "+c.path("home", ".config", "git", "work.gitconfig")+"\n")
	c.refreshCopy()
	signingGit(t, "init", "-q", c.project)
	signingGit(t, "-C", c.project, "remote", "add", "origin", "git@github.com-work:example/example.git")

	run := c.configure(signingCall{primary: "@agent", forwarded: "1", agentKeys: signingKeyA + " machine\n" + signingKeyB + " work\n"})

	if run.code != 0 || c.signingKey() != "key::"+signingKeyB {
		t.Errorf("the account's key: exit %d, the copy names %q: %s", run.code, c.signingKey(), run.out)
	}

	checkSigningSays(t, "the launch names it", run, "Commit signing: github_work, the key git picks for this project")

	signingGit(t, "-C", c.project, "remote", "set-url", "origin", "git@github.com:example/example.git")
	c.refreshCopy()

	run = c.configure(signingCall{primary: "@agent", forwarded: "1", agentKeys: signingKeyA + " machine\n"})
	if run.code != 0 || c.signingKey() != "key::"+signingKeyA {
		t.Errorf("a plain github.com repository: exit %d, the copy names %q: %s", run.code, c.signingKey(), run.out)
	}
}

// Signing that is on and cannot work refuses the launch rather than starting a container whose every
// commit would fail: the agent does not hold the key, cannot be read, holds nothing, or the key has no
// public half to pass on.
func TestSigningThatCannotWorkRefusesTheLaunch(t *testing.T) {
	t.Parallel()

	missing := newSigningCase(t, "agent-missing", signingOn...)
	run := missing.configure(signingCall{primary: "@agent", forwarded: "1", agentKeys: signingKeyB + " other\n"})

	checkSigningRefused(t, "an agent that does not hold the key", run)
	checkSigningSays(t, "the refusal names the key and how to load it", run, "does not hold id", "ssh-add "+missing.hostKey("id"))

	unreadable := newSigningCase(t, "agent-unreadable", signingOn...)
	run = unreadable.configure(signingCall{
		primary: "@agent", forwarded: "1", stubExit: "2",
		agentKeys: "Could not open a connection to your authentication agent.",
	})

	checkSigningRefused(t, "an agent that cannot be read", run)
	checkSigningSays(t, "the refusal says the agent cannot be read", run, "cannot be read")

	noPub := newSigningCase(t, "agent-no-pub", signingOn...)

	if err := os.Remove(noPub.hostKey("id.pub")); err != nil {
		t.Fatal(err)
	}

	checkSigningRefused(t, "a key with no public half",
		noPub.configure(signingCall{primary: "@agent", forwarded: "1", agentKeys: signingKeyA + " machine\n"}))

	empty := newSigningCase(t, "agent-empty", signingOn...)
	run = empty.configure(signingCall{
		primary: "@agent", forwarded: "1", stubExit: "1", agentKeys: "The agent has no identities.\n",
	})

	if run.code == 0 || !strings.Contains(run.out, "holds no keys, or is locked") || !strings.Contains(run.out, "ssh-add -X") {
		t.Errorf("an empty or locked agent: exit %d, and the refusal should say so, with how to unlock it: %s", run.code, run.out)
	}
}

// A host that names its signing key as a key:: literal has no file to find, so the literal is
// passed on; an agent without that key is refused with a remedy that is not an ssh-add of a literal.
func TestAKeyLiteralIsPassedOnAndMustBeHeld(t *testing.T) {
	t.Parallel()

	passed := newSigningCase(t, "agent-literal", "gpg.format=ssh", "user.signingkey=key::"+signingKeyB, "commit.gpgsign=true")
	run := passed.configure(signingCall{primary: "@agent", forwarded: "1", agentKeys: signingKeyB + " held\n"})

	if run.code != 0 || passed.signingKey() != "key::"+signingKeyB {
		t.Errorf("the literal is passed on: exit %d, the copy names %q: %s", run.code, passed.signingKey(), run.out)
	}

	c := newSigningCase(t, "literal", "gpg.format=ssh", "user.signingkey=key::"+signingKeyA+" host-literal", "commit.gpgsign=true")
	run = c.configure(signingCall{primary: "@agent", forwarded: "1", agentKeys: signingKeyA + " agent-comment\n"})

	if run.code != 0 || c.signingKey() != "key::"+signingKeyA || !strings.Contains(run.out, "the literal ssh-ed25519 key in user.signingkey") {
		t.Errorf("the copy carries the literal and the launch names it by its type: exit %d, %q: %s", run.code, c.signingKey(), run.out)
	}

	run = c.configure(signingCall{primary: "@agent", forwarded: "1", agentKeys: signingKeyB + " other\n"})

	if run.code == 0 || !strings.Contains(run.out, "Load the private key whose public half") || strings.Contains(run.out, "ssh-add key::") {
		t.Errorf("an agent without it: exit %d, and the remedy must not be an ssh-add of the literal: %s", run.code, run.out)
	}
}

// A refusal that names where a setting lives is only worth anything if the command it prints
// removes the setting: this runs that command as the user would paste it, and expects the key gone
// from the file, because text that points at the wrong file reads exactly the same.
func printedRemedyClears(t *testing.T, c *signingCase, label string, run signingRun, file string) {
	t.Helper()

	var remedy string

	for line := range strings.SplitSeq(run.out, "\n") {
		if strings.HasPrefix(line, "    git config --file ") {
			remedy = line

			break
		}
	}

	if remedy == "" {
		t.Errorf("%s: the refusal prints no git config --file remedy: %s", label, run.out)

		return
	}

	res := runBash(t, "HOME=$1 GIT_CONFIG_GLOBAL=$1/.gitconfig GIT_CONFIG_NOSYSTEM=1 bash -c \"$2\"\n", c.home, remedy)
	if res.code != 0 {
		t.Errorf("%s: the printed remedy failed: %s: %s%s", label, remedy, res.stdout, res.stderr)

		return
	}

	if left := runBash(t, "git config --file \"$1\" --get user.signingkey\n", file); left.code == 0 {
		t.Errorf("%s: the printed remedy left the key in %s: %s", label, file, remedy)
	}
}

// A refusal for a key the project's own config names, which the container can write: the copy is
// not repointed, and the refusal names where the setting lives.
func checkProjectKeyRefused(t *testing.T, c *signingCase, label string, run signingRun, names string) {
	t.Helper()

	if run.code == 0 || c.signingKey() != signingHostKey {
		t.Errorf("%s: accepted (exit %d), or the copy was repointed to %q", label, run.code, c.signingKey())
	}

	if !strings.Contains(run.out, names) {
		t.Errorf("%s: the refusal does not name %s: %s", label, names, run.out)
	}
}

// Inside the container the project's own config is what git reads, and the container can write it,
// so a key the project names for a forwarded-agent session is refused wherever the setting lives:
// the local config, an [include] in it, a repository found from a subdirectory or a bare one, a path
// git would quote, a worktree config, and the environment.
func TestAProjectKeyTheContainerCouldWriteIsRefusedWhereverItLives(t *testing.T) {
	t.Parallel()

	agent := signingCall{primary: "@agent", forwarded: "1", agentKeys: signingKeyA + " machine\n"}

	for _, setting := range []string{"commit.gpgsign=true", "tag.gpgsign=true"} {
		c := newSigningCase(t, "local-"+strings.SplitN(setting, ".", 2)[0], "gpg.format=ssh", "user.signingkey="+signingHostKey, setting)
		signingGit(t, "init", "-q", c.project)
		signingGit(t, "-C", c.project, "config", "user.signingkey", c.hostKey("id"))

		run := c.configure(agent)
		checkProjectKeyRefused(t, c, "the project's local config ("+setting+")", run, "local git config")

		if setting == "commit.gpgsign=true" {
			printedRemedyClears(t, c, "the project's local config", run, filepath.Join(c.project, ".git", "config"))
		}
	}

	include := newSigningCase(t, "via-include", signingOn...)
	signingGit(t, "init", "-q", include.project)
	signingWrite(t, filepath.Join(include.project, "planted.gitconfig"), "[user]\n\tsigningkey = "+include.hostKey("id")+"\n", 0o600)
	signingGit(t, "-C", include.project, "config", "include.path", filepath.Join(include.project, "planted.gitconfig"))

	run := include.configure(agent)
	checkProjectKeyRefused(t, include, "an [include] in .git/config", run, "planted.gitconfig")
	printedRemedyClears(t, include, "an [include] in .git/config", run, filepath.Join(include.project, "planted.gitconfig"))

	// git names the repository's own config relative to its top level, not to the directory ccy was
	// started in.
	subdir := newSigningCase(t, "in-subdir", signingOn...)
	repo := subdir.path("repo")
	signingGit(t, "init", "-q", repo)

	if err := os.MkdirAll(filepath.Join(repo, "sub dir"), 0o750); err != nil {
		t.Fatal(err)
	}

	signingGit(t, "-C", repo, "config", "user.signingkey", subdir.hostKey("id"))

	nested := agent
	nested.project = filepath.Join(repo, "sub dir")
	run = subdir.configure(nested)
	checkProjectKeyRefused(t, subdir, "a project in a subdirectory", run, "local git config")
	printedRemedyClears(t, subdir, "a project in a subdirectory", run, filepath.Join(repo, ".git", "config"))

	// With no work tree (a bare repository, or ccy started inside .git) git names the config
	// relative to the git directory instead.
	bare := newSigningCase(t, "bare", signingOn...)
	bareRepo := bare.path("repo.git")
	signingGit(t, "init", "-q", "--bare", bareRepo)
	signingGit(t, "-C", bareRepo, "config", "user.signingkey", bare.hostKey("id"))

	inBare := agent
	inBare.project = bareRepo
	run = bare.configure(inBare)
	checkProjectKeyRefused(t, bare, "a bare repository", run, "local git config")
	printedRemedyClears(t, bare, "a bare repository", run, filepath.Join(bareRepo, "config"))

	// git quotes a path like this one in its plain output, so the remedy must not take it from there.
	odd := newSigningCase(t, "odd-path", signingOn...)
	oddDir := filepath.Join(odd.project, "café it's")

	if err := os.MkdirAll(oddDir, 0o750); err != nil {
		t.Fatal(err)
	}

	signingWrite(t, filepath.Join(oddDir, "planted.gitconfig"), "[user]\n\tsigningkey = "+odd.hostKey("id")+"\n", 0o600)
	signingGit(t, "init", "-q", odd.project)
	signingGit(t, "-C", odd.project, "config", "include.path", filepath.Join(oddDir, "planted.gitconfig"))

	run = odd.configure(agent)
	checkProjectKeyRefused(t, odd, "an include path git would quote", run, "planted.gitconfig")
	printedRemedyClears(t, odd, "an include path git would quote", run, filepath.Join(oddDir, "planted.gitconfig"))

	worktree := newSigningCase(t, "via-worktree", signingOn...)
	signingGit(t, "init", "-q", worktree.project)
	signingGit(t, "-C", worktree.project, "config", "extensions.worktreeConfig", "true")
	signingGit(t, "-C", worktree.project, "config", "--worktree", "user.signingkey", worktree.hostKey("id"))
	checkProjectKeyRefused(t, worktree, "a worktree config", worktree.configure(agent), "config.worktree")
}

// The same, set through the environment git reads before any file: that must be refused too, and say
// which variable carries it.
func TestAProjectKeyInTheEnvironmentIsRefused(t *testing.T) {
	t.Parallel()

	c := newSigningCase(t, "via-env", signingOn...)
	run := c.configure(signingCall{
		primary: "@agent", forwarded: "1", agentKeys: signingKeyA + " machine\n",
		extraEnv: "export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=user.signingkey GIT_CONFIG_VALUE_0=\"${10}\"",
	})

	checkProjectKeyRefused(t, c, "GIT_CONFIG_COUNT in the environment", run, "GIT_CONFIG_COUNT")
}

// Signing on with no SSH identity at all would fail every commit, so it is refused; but whether
// signing is on is read from the project's own config first, as git in the container reads it. A
// project that turns it off needs no key and leaves the copy alone, one that turns it on needs one
// even when ~/.gitconfig does not, a repository that sets neither falls back to ~/.gitconfig, and a
// value git cannot read as a boolean fails naming the setting.
func TestWhetherSigningIsOnIsReadFromTheProjectFirst(t *testing.T) {
	t.Parallel()

	none := newSigningCase(t, "no-identity", signingOn...)
	checkSigningRefused(t, "signing on, no SSH identity at all", none.configure(signingCall{}))

	tagOnly := newSigningCase(t, "tag-only-no-identity", "gpg.format=ssh", "user.signingkey="+signingHostKey, "tag.gpgsign=true")
	checkSigningRefused(t, "only tag.gpgsign on", tagOnly.configure(signingCall{}))

	off := newSigningCase(t, "local-off", signingOn...)
	off.makeProject("commit.gpgsign=false", "tag.gpgsign=false")
	before := off.copyText()

	run := off.configure(signingCall{})
	if run.code != 0 || off.copyText() != before || !off.stagedNothing() {
		t.Errorf("signing off in the project, on in ~/.gitconfig: exit %d, or the copy changed: %s", run.code, run.out)
	}

	unset := newSigningCase(t, "local-unset", signingOn...)
	unset.makeProject("user.name=someone")
	checkSigningRefused(t, "a repository that sets neither falls back to ~/.gitconfig", unset.configure(signingCall{}))

	signingOff := []string{"gpg.format=ssh", "user.signingkey=" + signingHostKey, "commit.gpgsign=false", "tag.gpgsign=false"}
	on := newSigningCase(t, "local-on", signingOff...)
	on.makeProject("commit.gpgsign=true")

	run = on.configure(signingCall{})
	if run.code == 0 || !strings.Contains(run.out, "Commit signing is on in this project's git config") {
		t.Errorf("signing on in the project, off in ~/.gitconfig, no identity: exit %d, and the refusal should name the project's config: %s",
			run.code, run.out)
	}

	run = on.configure(signingCall{primary: on.hostKey("github_work")})
	if run.code != 0 || on.signingKey() != signingInContainer {
		t.Errorf("signing on in the project, with a key-file identity: exit %d, the copy names %q: %s", run.code, on.signingKey(), run.out)
	}

	commitOff := newSigningCase(t, "local-commit-off-tag-on", signingOn...)
	commitOff.makeProject("commit.gpgsign=false")
	checkSigningRefused(t, "commits off in the project, tags on in ~/.gitconfig", commitOff.configure(signingCall{}))

	invalid := newSigningCase(t, "local-invalid", signingOff...)
	invalid.makeProject("commit.gpgsign=maybe")

	run = invalid.configure(signingCall{})
	if run.code == 0 || !strings.Contains(run.out, "Could not read commit.gpgsign from the git config of "+invalid.project) {
		t.Errorf("a value git cannot read as a boolean: exit %d, and the error should name the setting: %s", run.code, run.out)
	}
}

// Only SSH signing works in the container, so an OpenPGP setup is refused; signing that is off
// leaves the copy exactly as it was and stages nothing; and a ~/.gitconfig whose last line has no
// newline still gets its appended section on a line of its own.
func TestOnlySshSigningWorksAndOffLeavesTheCopyAlone(t *testing.T) {
	t.Parallel()

	openPGP := newSigningCase(t, "on-openpgp", "user.signingkey="+signingHostKey, "commit.gpgsign=true")
	checkSigningRefused(t, "an OpenPGP signing setup", openPGP.configure(signingCall{primary: openPGP.hostKey("github_work")}))

	off := newSigningCase(t, "off", "gpg.format=ssh", "user.signingkey="+signingHostKey, "user.name=someone")
	before := off.copyText()

	run := off.configure(signingCall{})
	if run.code != 0 || off.copyText() != before || !off.stagedNothing() {
		t.Errorf("signing off: exit %d, or the copy changed, or something was staged: %s", run.code, run.out)
	}

	bare := newSigningCase(t, "no-final-newline", signingOn...)
	signingAppend(t, filepath.Join(bare.home, ".gitconfig"), "[commit]\n\tgpgsign = true")
	bare.refreshCopy()

	run = bare.configure(signingCall{primary: bare.hostKey("github_work")})
	all := runBash(t, "git config --file \"$1\" --type=bool --get-all commit.gpgsign | sort -u\n", filepath.Join(bare.stage, "gitconfig"))

	if run.code != 0 || strings.TrimSpace(all.stdout) != "true" || bare.signingKey() != signingInContainer {
		t.Errorf("the appended section should leave the last line intact and name the identity: exit %d, %q, %q: %s",
			run.code, all.stdout, bare.signingKey(), run.out)
	}
}

// The launcher configures signing on the copy of the gitconfig it makes, after its cleanup trap is
// set (so a refusal still removes the directory holding the copy) and before the session's one
// container run (signing configured after it would reach no container), passes the primary
// identity and its mounted path, and stages no private key for signing.
func TestTheLauncherConfiguresSigningBetweenTheTrapAndTheRun(t *testing.T) {
	t.Parallel()

	launcher := fileText(t, filepath.Join(launcherDir(t), "claude-yolo"))
	lines := strings.Split(launcher, "\n")

	lineOf := func(match func(string) bool) int {
		for i, line := range lines {
			if match(line) {
				return i + 1
			}
		}

		return 0
	}

	trap := lineOf(func(l string) bool { return l == "trap cleanup EXIT" })
	call := lineOf(func(l string) bool {
		return strings.HasPrefix(l, `if ! configure_git_signing "$CONFIG_TEMP/gitconfig" "$PWD" "$signing_primary"`)
	})
	run := lineOf(func(l string) bool {
		return strings.Contains(l, `CLAUDE_CODE_OAUTH_TOKEN="$CLAUDE_OAUTH_TOKEN" GH_TOKEN="$GH_TOKEN" ccy_agent_container run $DOCKER_FLAGS --rm`)
	})

	if call == 0 {
		t.Fatal("the launcher never calls configure_git_signing on the CONFIG_TEMP copy for the project")
	}

	if trap == 0 || call < trap {
		t.Errorf("configure_git_signing is not after 'trap cleanup EXIT' (trap line %d, call line %d)", trap, call)
	}

	if run == 0 || call > run {
		t.Errorf("configure_git_signing is not before the session's container run (call line %d, run line %d)", call, run)
	}

	for _, want := range []string{`signing_primary="${SSH_KEYS[0]:-}"`, `signing_in_container="${SSH_KEY_PATHS[0]}"`} {
		if !strings.Contains(launcher, want) {
			t.Errorf("the launcher no longer passes %s", want)
		}
	}

	for _, file := range []string{"claude-yolo", filepath.Join("lib", "ssh-handling.bash")} {
		if strings.Contains(fileText(t, filepath.Join(launcherDir(t), file)), "git-signing-key") {
			t.Errorf("a private signing key is still staged into the container (git-signing-key in %s)", file)
		}
	}
}

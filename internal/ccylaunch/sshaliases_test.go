package ccylaunch

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Ports scripts/test-ccy-ssh-handling.bash, first batch: deploy-key alias resolution, the alias
// stanza, forwarded-agent checks and the GitHub identity probe (lib/ssh-handling.bash). Every
// case runs the real library against a stub ssh and ssh-add placed first on PATH, so no network,
// agent or real key is touched, and a path that reaches the real network fails instead of hanging.

// sshStub answers `ssh -G <alias>` from a per-alias fixture file and `ssh -T` with a canned GitHub
// greeting; anything else is an error.
const sshStub = `#!/usr/bin/env bash
set -u
[ -z "${STUB_SSH_ARGV_LOG:-}" ] || printf '%s\n' "$@" >>"$STUB_SSH_ARGV_LOG"
mode=""
target=""
for a in "$@"; do
    case "$a" in
        -G) mode="G" ;;
        -T) mode="T" ;;
        -*) ;;
        *) target="$a" ;;
    esac
done
case "$mode" in
    G)
        if [ -n "${STUB_SSH_G_FAIL:-}" ]; then echo "ssh: bad configuration option" >&2; exit 255; fi
        f="${STUB_SSH_G_DIR:?}/$target"
        if [ -f "$f" ]; then cat "$f"; exit 0; fi
        printf 'hostname %s\nport 22\nuser %s\nidentityfile ~/keys/default\n' "$target" "${USER:-nobody}"
        exit 0
        ;;
    T)
        if [ -n "${STUB_SSH_HANG:-}" ] && [ "${STUB_SSH_HANG_TARGET:-$target}" = "$target" ]; then
            sleep "$STUB_SSH_HANG"
        fi
        printf '%s\n' "${STUB_GREETING:?}" >&2
        exit 1
        ;;
    *)
        echo "stub ssh: unexpected invocation: $*" >&2
        exit 99
        ;;
esac
`

const sshAddStub = `#!/usr/bin/env bash
printf '%s' "${STUB_SSH_ADD_OUT:-}"
exit "${STUB_SSH_ADD_RC:?}"
`

// sshCall sources the libraries as the launcher's tests need them and runs the words given.
const sshCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 91
source "$1/lib/unattended-stop.bash" || exit 92
shift
"$@"
`

// sshCallGlobals is sshCall, then prints the four alias globals the call left behind.
const sshCallGlobals = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 91
source "$1/lib/unattended-stop.bash" || exit 92
shift
GITHUB_ALIAS_HOST=stale GITHUB_ALIAS_HOSTNAME=stale GITHUB_ALIAS_PORT=stale GITHUB_ALIAS_KEY=stale
"$@"
rc=$?
printf 'GLOBALS host=%s hostname=%s port=%s key=%s\n' "$GITHUB_ALIAS_HOST" "$GITHUB_ALIAS_HOSTNAME" \
    "$GITHUB_ALIAS_PORT" "$GITHUB_ALIAS_KEY"
exit "$rc"
`

// sshComposeCall runs compose_ssh_alias_exports and prints what it exported.
const sshComposeCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 91
shift
SSH_CONFIG_EXTRA_B64="" SSH_KNOWN_HOSTS_PINS=""
compose_ssh_alias_exports "$@" || exit 1
printf 'PINS=%s\n' "$SSH_KNOWN_HOSTS_PINS"
printf '%s' "$SSH_CONFIG_EXTRA_B64" | base64 -d
`

type sshWorld struct {
	*handoffWorld
	keys string
	bin  string
}

func newSSHWorld(t *testing.T) *sshWorld {
	t.Helper()

	base := newHandoffWorld(t)
	w := &sshWorld{handoffWorld: base, keys: filepath.Join(base.scratch, "keys"), bin: filepath.Join(base.scratch, "bin")}

	// Read through fileText so the Go test cache sees the library, which only a bash child sources.
	if fileText(t, filepath.Join(w.lib, "lib", "ssh-handling.bash")) == "" {
		t.Fatal("lib/ssh-handling.bash is empty")
	}

	gDir := filepath.Join(base.scratch, "ssh-G")

	for _, dir := range []string{w.keys, w.bin, gDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}

	for name, body := range map[string]string{"ssh": sshStub, "ssh-add": sshAddStub} {
		if err := rootfs.WriteFile(filepath.Join(w.bin, name), []byte(body), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	// The key the aliases point at; an alias whose key is missing.
	for _, name := range []string{"project_a", "project_b"} {
		if err := rootfs.WriteFile(filepath.Join(w.keys, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	missing := filepath.Join(w.keys, "does_not_exist")
	good := filepath.Join(w.keys, "project_a")

	for name, body := range map[string]string{
		"gh-alias-a":          fmt.Sprintf("hostname ssh.github.com\nport 443\nuser git\nidentityfile %s\nidentitiesonly yes\n", good),
		"gh-alias-second-key": fmt.Sprintf("hostname github.com\nport 22\nuser git\nidentityfile %s\nidentityfile %s\n", missing, good),
		"gh-alias-missing":    fmt.Sprintf("hostname github.com\nport 22\nuser git\nidentityfile %s\n", missing),
		"not-github":          fmt.Sprintf("hostname gitlab.example.com\nport 22\nuser git\nidentityfile %s\n", good),
		// As ssh -G really prints it: the tilde unexpanded (measured on OpenSSH 10).
		"gh-alias-two-keys": fmt.Sprintf("hostname github.com\nport 22\nuser git\nidentityfile %s\nidentityfile %s\n",
			good, filepath.Join(w.keys, "project_b")),
		"gh-alias-tilde": "hostname ssh.github.com\nport 443\nuser git\nidentityfile ~/keys/project_a\n",
	} {
		if err := rootfs.WriteFile(filepath.Join(gDir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return w
}

// run is a library call under the stubs; extra is added to an environment that has no unattended
// or agent variables, with git held inside the scratch directory.
func (w *sshWorld) run(script string, extra []string, words ...string) bashResult {
	w.t.Helper()

	env := w.environ(append([]string{
		"PATH=" + w.bin + ":" + os.Getenv("PATH"),
		"STUB_SSH_G_DIR=" + filepath.Join(w.scratch, "ssh-G"),
		"GIT_CEILING_DIRECTORIES=" + filepath.Dir(w.scratch),
		"HOME=" + w.scratch,
	}, extra...)...)

	return w.bashIn(script, env, append([]string{w.lib}, words...)...)
}

func (w *sshWorld) call(extra []string, words ...string) bashResult {
	w.t.Helper()

	return w.run(sshCall, extra, words...)
}

func TestResolveGithubSSHAlias(t *testing.T) {
	t.Parallel()

	w := newSSHWorld(t)
	key := filepath.Join(w.keys, "project_a")

	for _, tc := range []struct {
		name, host string
		extra      []string
		code       int
		out        string
	}{
		{"a GitHub alias over 443 gives hostname, port and the existing key", "gh-alias-a", nil, 0, "ssh.github.com\t443\t" + key},
		{"the first EXISTING identity file wins, not the first listed", "gh-alias-second-key", nil, 0, "github.com\t22\t" + key},
		{"an alias with no existing key gives an empty key field and still succeeds", "gh-alias-missing", nil, 0, "github.com\t22\t"},
		{"a ~/ IdentityFile is expanded against HOME before the existence test", "gh-alias-tilde", []string{"HOME=" + w.scratch}, 0, "ssh.github.com\t443\t" + key},
		{"an alias bound to a non-GitHub host is refused", "not-github", nil, 1, ""},
		{"literal github.com is not an alias", "github.com", nil, 1, ""},
		{"literal ssh.github.com is not an alias", "ssh.github.com", nil, 1, ""},
		{"with two existing keys the first listed wins", "gh-alias-two-keys", nil, 0, "github.com\t22\t" + key},
		{"an empty host is refused", "", nil, 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w.t = t

			got := w.call(tc.extra, "resolve_github_ssh_alias", tc.host)
			if got.code != tc.code || strings.TrimSuffix(got.stdout, "\n") != tc.out {
				t.Errorf("exit %d, stdout %q; want exit %d, stdout %q (stderr %q)", got.code, got.stdout, tc.code, tc.out, got.stderr)
			}
		})
	}
}

func TestRemoteSSHHostAndAliasOwnerRepo(t *testing.T) {
	t.Parallel()

	w := newSSHWorld(t)

	for url, want := range map[string]string{
		"git@gh-alias-a:owner/repo.git":           "gh-alias-a",
		"ssh://git@gh-alias-a/owner/repo.git":     "gh-alias-a",
		"ssh://git@gh-alias-a:443/owner/repo.git": "gh-alias-a",
		"git@github.com:owner/repo.git":           "github.com",
		"https://github.com/owner/repo":           "",
		"git@gh-alias-a/path:owner/repo.git":      "",
		"":                                        "",
	} {
		t.Run("host of "+url, func(t *testing.T) {
			w.t = t

			if got := w.call(nil, "remote_ssh_host", url); strings.TrimSpace(got.stdout) != want {
				t.Errorf("host %q, want %q", got.stdout, want)
			}
		})
	}

	// The forms that always worked must keep working; the alias forms are accepted only when ssh -G
	// says the alias is GitHub.
	for url, want := range map[string]string{
		"git@github.com:owner/repo.git":             "owner/repo",
		"git@github.com-work:owner/repo.git":        "owner/repo",
		"https://github.com/owner/repo.git":         "owner/repo",
		"ssh://git@github.com:443/owner/repo.git":   "owner/repo",
		"git@gh-alias-a:owner/repo.git":             "owner/repo",
		"ssh://git@gh-alias-a/owner/repo.git":       "owner/repo",
		"git@not-github:owner/repo.git":             "",
		"https://gitlab.example.com/owner/repo.git": "",
	} {
		t.Run("owner/repo of "+url, func(t *testing.T) {
			w.t = t

			got := w.call(nil, "parse_github_owner_repo", url)
			if want == "" && (got.code == 0 || got.stdout != "") {
				t.Errorf("exit %d, stdout %q; want no match", got.code, got.stdout)
			}

			if want != "" && (got.code != 0 || strings.TrimSpace(got.stdout) != want) {
				t.Errorf("exit %d, stdout %q; want %q", got.code, got.stdout, want)
			}
		})
	}
}

func gitRepoWithRemote(t *testing.T, dir, url string) {
	t.Helper()

	for _, args := range [][]string{{"init", "-q", dir}, {"-C", dir, "remote", "add", "origin", url}} {
		if out, err := exec.CommandContext(t.Context(), "git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
}

func TestDetectProjectGithubAlias(t *testing.T) {
	t.Parallel()

	w := newSSHWorld(t)
	key := filepath.Join(w.keys, "project_a")

	repos := map[string]string{
		"repo-alias":   "git@gh-alias-a:owner/repo.git",
		"repo-literal": "git@github.com:owner/repo.git",
		"repo-missing": "git@gh-alias-missing:owner/repo.git",
		"repo-other":   "git@not-github:owner/repo.git",
	}
	for name, url := range repos {
		gitRepoWithRemote(t, filepath.Join(w.scratch, name), url)
	}

	detect := func(repo string) bashResult {
		return w.run(sshCallGlobals, nil, "detect_project_github_alias", filepath.Join(w.scratch, repo))
	}

	cleared := "GLOBALS host= hostname= port= key=\n"

	got := detect("repo-alias")
	want := "GLOBALS host=gh-alias-a hostname=ssh.github.com port=443 key=" + key + "\n"

	if got.code != 0 || got.stdout != want {
		t.Errorf("an alias remote: exit %d, %q; want all four globals set: %q", got.code, got.stdout, want)
	}

	for _, repo := range []string{"repo-literal", "repo-other"} {
		if got := detect(repo); got.code != 1 || got.stdout != cleared {
			t.Errorf("%s: exit %d, %q; want exit 1 and the globals cleared", repo, got.code, got.stdout)
		}
	}

	missing := detect("repo-missing")
	if missing.code != 2 || !strings.Contains(missing.stderr, "gh-alias-missing") || !strings.Contains(missing.stderr, "does_not_exist") {
		t.Errorf("a GitHub alias whose key file is missing: exit %d, stderr %q; want 2 naming the alias and the path", missing.code, missing.stderr)
	}

	if got := w.run(sshCallGlobals, nil, "detect_project_github_alias", w.scratch); got.code != 1 {
		t.Errorf("not a git repository: exit %d, want 1", got.code)
	}
}

func TestRenderSSHAliasStanzaAndExports(t *testing.T) {
	t.Parallel()

	w := newSSHWorld(t)

	stanza := func(args ...string) string {
		t.Helper()

		return w.call(nil, append([]string{"render_ssh_alias_stanza"}, args...)...).stdout
	}

	for name, tc := range map[string]struct {
		args []string
		want string
	}{
		"IdentitiesOnly yes when no agent is forwarded": {
			[]string{"gh-alias-a", "ssh.github.com", "443", "/root/.ssh/key_0", "yes"},
			"Host gh-alias-a\n    HostName ssh.github.com\n    Port 443\n    User git\n    IdentityFile /root/.ssh/key_0\n    IdentitiesOnly yes\n",
		},
		"no IdentitiesOnly when an agent is forwarded": {
			[]string{"gh-alias-a", "github.com", "22", "/root/.ssh/key_1", "no"},
			"Host gh-alias-a\n    HostName github.com\n    Port 22\n    User git\n    IdentityFile /root/.ssh/key_1\n",
		},
		"no IdentityFile and no IdentitiesOnly with no mounted alias key": {
			[]string{"gh-alias-a", "ssh.github.com", "443", "", "yes"},
			"Host gh-alias-a\n    HostName ssh.github.com\n    Port 443\n    User git\n",
		},
	} {
		t.Run(name, func(t *testing.T) {
			w.t = t

			if got := stanza(tc.args...); got != tc.want {
				t.Errorf("stanza:\n%q\nwant:\n%q", got, tc.want)
			}
		})
	}

	t.Run("a 443 alias exports the stanza and a [ssh.github.com]:443 pin", func(t *testing.T) {
		w.t = t
		got := w.run(sshComposeCall, nil, "gh-alias-a", "ssh.github.com", "443", "/root/.ssh/key_0", "yes")
		want := "PINS=ssh.github.com:443\n" + stanza("gh-alias-a", "ssh.github.com", "443", "/root/.ssh/key_0", "yes")

		if got.code != 0 || strings.TrimRight(got.stdout, "\n") != strings.TrimRight(want, "\n") {
			t.Errorf("exit %d, %q; want %q", got.code, got.stdout, want)
		}
	})

	t.Run("github.com:22 adds no pin, the entrypoint already pins it", func(t *testing.T) {
		w.t = t
		got := w.run(sshComposeCall, nil, "gh-alias-a", "github.com", "22", "/root/.ssh/key_0", "yes")
		if got.code != 0 || !strings.HasPrefix(got.stdout, "PINS=\n") {
			t.Errorf("exit %d, %q; want an empty pin", got.code, got.stdout)
		}
	})
}

func TestSSHAgentUsable(t *testing.T) {
	t.Parallel()

	w := newSSHWorld(t)

	sock := filepath.Join(w.scratch, "agent.sock")
	if err := rootfs.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		extra []string
		code  int
	}{
		{"SSH_AUTH_SOCK unset", []string{"STUB_SSH_ADD_RC=0"}, 1},
		{"SSH_AUTH_SOCK names nothing on disk", []string{"SSH_AUTH_SOCK=" + filepath.Join(w.scratch, "nope"), "STUB_SSH_ADD_RC=0"}, 1},
		{"ssh-add cannot connect (rc 2)", []string{"SSH_AUTH_SOCK=" + sock, "STUB_SSH_ADD_RC=2"}, 1},
		{"an agent with no identities (rc 1)", []string{"SSH_AUTH_SOCK=" + sock, "STUB_SSH_ADD_RC=1"}, 1},
		{"an agent with identities (rc 0)", []string{"SSH_AUTH_SOCK=" + sock, "STUB_SSH_ADD_RC=0"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w.t = t

			if got := w.call(tc.extra, "ssh_agent_usable"); got.code != tc.code {
				t.Errorf("exit %d, want %d (stderr %q)", got.code, tc.code, got.stderr)
			}
		})
	}
}

func greeting(who string) string {
	return "STUB_GREETING=Hi " + who + "! You've successfully authenticated, but GitHub does not provide shell access."
}

func TestGithubProbeIdentity(t *testing.T) {
	t.Parallel()

	w := newSSHWorld(t)
	key := filepath.Join(w.keys, "project_a")

	sock := filepath.Join(w.scratch, "agent.sock")
	if err := rootfs.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	probe := func(extra []string, identity, host, port string) bashResult {
		return w.call(extra, "_github_probe_identity", identity, host, port)
	}

	for name, tc := range map[string]struct {
		extra               []string
		identity, host, prt string
		want                string
	}{
		"an account key gives the login":         {[]string{greeting("someone")}, key, "github.com", "22", "someone"},
		"a deploy key gives owner/repo":          {[]string{greeting("owner/repo")}, key, "ssh.github.com", "443", "owner/repo"},
		"the ssh-agent sentinel asks the agent":  {[]string{"SSH_AUTH_SOCK=" + sock, greeting("person")}, "ssh-agent", "github.com", "22", "person"},
		"unattended, an answer in time is taken": {[]string{"CCY_UNATTENDED_LAUNCH=true", "CCY_UNATTENDED_PROBE_SECONDS=10", greeting("prompt")}, key, "github.com", "22", "prompt"},
		"attended, a slow answer is waited for":  {[]string{"CCY_UNATTENDED_LAUNCH=false", "STUB_SSH_HANG=3", greeting("patient")}, key, "github.com", "22", "patient"},
	} {
		t.Run(name, func(t *testing.T) {
			w.t = t

			got := probe(tc.extra, tc.identity, tc.host, tc.prt)
			if strings.TrimSpace(got.stdout) != tc.want {
				t.Errorf("identity %q, want %q (stderr %q)", got.stdout, tc.want, got.stderr)
			}

			if got.stderr != "" {
				t.Errorf("a probe that authenticates says nothing on stderr, got %q", got.stderr)
			}
		})
	}
}

func TestAGithubProbeOfARejectedKeyGivesNothingAndPassesOnSSHsReply(t *testing.T) {
	t.Parallel()

	w := newSSHWorld(t)

	got := w.call([]string{"STUB_GREETING=git@github.com: Permission denied (publickey)."},
		"_github_probe_identity", filepath.Join(w.keys, "project_a"), "github.com", "22")
	if got.stdout != "" {
		t.Errorf("identity %q, want none", got.stdout)
	}

	for _, want := range []string{"github.com:22", "Permission denied (publickey)"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("no %q on stderr: %q", want, got.stderr)
		}
	}
}

// An unattended launch has nobody to answer an agent that asks before signing, so the probe is
// bounded there and says why it gave up; the exit status is CCY_EXIT_UNATTENDED_STOP. The stub
// hangs for 30 s and the bound is 2 s, so an unbounded probe could not return this status.
func TestAnUnattendedGithubProbeThatNeverAnswersGivesUpWithTheUnattendedStop(t *testing.T) {
	t.Parallel()

	w := newSSHWorld(t)

	sock := filepath.Join(w.scratch, "agent.sock")
	if err := rootfs.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	got := w.call([]string{
		"CCY_UNATTENDED_LAUNCH=true", "CCY_UNATTENDED_PROBE_SECONDS=2", "STUB_SSH_HANG=30",
		"SSH_AUTH_SOCK=" + sock, greeting("late"),
	}, "_github_probe_identity", "ssh-agent", "github.com", "22")

	if got.code != 88 || got.stdout != "" {
		t.Errorf("exit %d, identity %q; want 88 and none", got.code, got.stdout)
	}

	if !strings.Contains(got.stderr, "no answer") {
		t.Errorf("no reason on stderr: %q", got.stderr)
	}
}

// sshAgentProbeCall prints the probe's status and what it kept of ssh-add's output.
const sshAgentProbeCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 91
SSH_AGENT_PROBE_OUTPUT=stale
ssh_agent_usable
printf 'rc=%s out=%s\n' "$?" "$SSH_AGENT_PROBE_OUTPUT"
`

// ssh_agent_holds_key reads the listing ssh_agent_usable kept, so the listing is given by hand.
const sshHoldsKeyCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 91
SSH_AGENT_PROBE_OUTPUT=$2
shift 2
ssh_agent_holds_key "$@"
`

// What ssh_agent_holds_key matches on decides which key is mounted from the agent: the output of
// ssh-add must be kept, and a key is held only on its whole fingerprint.
func TestSSHAgentUsableKeepsWhatSSHAddSaid(t *testing.T) {
	t.Parallel()

	w := newSSHWorld(t)

	sock := filepath.Join(w.scratch, "agent.sock")
	if err := rootfs.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	for name, tc := range map[string]struct {
		extra []string
		want  string
	}{
		"a usable agent":        {[]string{"SSH_AUTH_SOCK=" + sock, "STUB_SSH_ADD_RC=0", "STUB_SSH_ADD_OUT=256 SHA256:abc key (ED25519)"}, "rc=0 out=256 SHA256:abc key (ED25519)\n"},
		"an agent with no keys": {[]string{"SSH_AUTH_SOCK=" + sock, "STUB_SSH_ADD_RC=1", "STUB_SSH_ADD_OUT=The agent has no identities."}, "rc=1 out=The agent has no identities.\n"},
		"no agent socket":       {[]string{"STUB_SSH_ADD_RC=0", "STUB_SSH_ADD_OUT=never read"}, "rc=1 out=\n"},
	} {
		t.Run(name, func(t *testing.T) {
			w.t = t

			if got := w.run(sshAgentProbeCall, tc.extra); got.stdout != tc.want {
				t.Errorf("%q, want %q", got.stdout, tc.want)
			}
		})
	}
}

func makeKeyPair(t *testing.T, dir, name string) string {
	t.Helper()

	path := filepath.Join(dir, name)
	if out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "fixture-"+name, "-f", path).CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen: %v: %s", err, out)
	}

	return path
}

func fingerprintLine(t *testing.T, key string) string {
	t.Helper()

	out, err := exec.CommandContext(t.Context(), "ssh-keygen", "-lf", key+".pub").Output()
	if err != nil {
		t.Fatal(err)
	}

	return strings.TrimSpace(string(out))
}

func TestSSHAgentHoldsKey(t *testing.T) {
	t.Parallel()

	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Fatalf("ssh-keygen is required for this test: %v", err)
	}

	w := newSSHWorld(t)
	dir := filepath.Join(w.scratch, "pairs")

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}

	alpha, beta, gamma := makeKeyPair(t, dir, "alpha"), makeKeyPair(t, dir, "beta"), makeKeyPair(t, dir, "gamma")
	alphaLine, betaLine := fingerprintLine(t, alpha), fingerprintLine(t, beta)

	noPub := filepath.Join(dir, "no-pub-key")
	if err := rootfs.WriteFile(noPub, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	badPub := filepath.Join(dir, "bad-pub-key")
	if err := rootfs.WriteFile(badPub, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(badPub+".pub", []byte("not a public key\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// A listing whose fingerprint merely CONTAINS alpha's: a substring match would call alpha held.
	fields := strings.Fields(alphaLine)
	longer := strings.Replace(alphaLine, fields[1], fields[1]+"EXTRA", 1)

	for _, tc := range []struct {
		name, listing, key string
		held               bool
	}{
		{"a key whose fingerprint the agent lists is held", alphaLine, alpha, true},
		{"a key the agent does not list is not held", alphaLine, beta, false},
		{"several identities: a listed key is held", betaLine + "\n" + alphaLine, alpha, true},
		{"several identities: the other listed key is held", betaLine + "\n" + alphaLine, beta, true},
		{"several identities: the unlisted key is not held", betaLine + "\n" + alphaLine, gamma, false},
		{"a key with no .pub beside it is not held", alphaLine, noPub, false},
		{"an unreadable .pub is not held", alphaLine, badPub, false},
		{"a fingerprint that merely contains the wanted one is not it", longer, alpha, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w.t = t

			got := w.run(sshHoldsKeyCall, nil, tc.listing, tc.key)
			if (got.code == 0) != tc.held {
				t.Errorf("exit %d, held should be %v (stderr %q)", got.code, tc.held, got.stderr)
			}
		})
	}
}

func TestGithubIdentityIsDeployKey(t *testing.T) {
	t.Parallel()

	w := newSSHWorld(t)

	for identity, want := range map[string]int{"owner/repo": 0, "someone": 1, "": 1} {
		t.Run("identity "+identity, func(t *testing.T) {
			w.t = t

			if got := w.call(nil, "github_identity_is_deploy_key", identity); got.code != want {
				t.Errorf("exit %d, want %d", got.code, want)
			}
		})
	}
}

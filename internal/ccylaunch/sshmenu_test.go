package ccylaunch

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Ports scripts/test-ccy-ssh-handling.bash, batch 2a: the key menu (discover_and_select_ssh_keys)
// with three account keys, with and without a key that can push, an alias key, and an agent that
// already holds a key. The function's collaborators are replaced as the bash suite replaces them;
// the real ssh-keygen makes real key pairs so a fingerprint can match.

// sshMenuCall runs the real menu with its collaborators stubbed, input on its stdin, and prints the
// menu, then a marker, the status and the keys it chose.
const sshMenuCall = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 91
source "$1/lib/unattended-stop.bash" || exit 92
HOME=$MENU_HOME
PROBE_LOG_DIR=$MENU_HOME
SSH_KEYS=()
detect_project_github_alias() {
    [ -n "${STUB_ALIAS_KEY:-}" ] || return 1
    GITHUB_ALIAS_KEY="$STUB_ALIAS_KEY"
    GITHUB_ALIAS_HOST=gh-alias-a GITHUB_ALIAS_HOSTNAME=ssh.github.com GITHUB_ALIAS_PORT=443
    return 0
}
ssh_agent_usable() {
    SSH_AGENT_PROBE_OUTPUT="${STUB_AGENT_LIST:-}"
    [ -n "$SSH_AGENT_PROBE_OUTPUT" ]
}
get_project_remote_url() { echo "git@github.com:owner/repo.git"; }
probe_gh_keys_for_remote() { [ -n "$MENU_WORKING" ] && printf '%s\n' "$MENU_WORKING"; return 0; }
{ discover_and_select_ssh_keys ccy < <(printf '%s' "$MENU_INPUT"); } 2>&1
rc=$?
printf '\n---KEYS---\nrc=%s\n' "$rc"
printf '%s\n' "${SSH_KEYS[@]}"
`

const menuMarker = "\n---KEYS---\n"

type menuWorld struct {
	*sshWorld
	home                string
	alpha, beta, gamma  string
	alphaLine, betaLine string
	replacer            *strings.Replacer
}

func newMenuWorld(t *testing.T) *menuWorld {
	t.Helper()

	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Fatalf("ssh-keygen is required for the agent-held cases: %v", err)
	}

	m := &menuWorld{sshWorld: newSSHWorld(t)}
	m.home = filepath.Join(m.scratch, "menu-home")
	dotSSH := filepath.Join(m.home, ".ssh")

	if err := os.MkdirAll(dotSSH, 0o700); err != nil {
		t.Fatal(err)
	}

	m.alpha = makeKeyPair(t, dotSSH, "github_alpha")
	m.beta = makeKeyPair(t, dotSSH, "github_beta")
	m.gamma = makeKeyPair(t, dotSSH, "github_gamma")
	m.alphaLine, m.betaLine = fingerprintLine(t, m.alpha), fingerprintLine(t, m.beta)
	// Longer names first: a replacer takes the first argument that matches.
	m.replacer = strings.NewReplacer(
		"@alphaL", m.alphaLine, "@betaL", m.betaLine,
		"@alpha", m.alpha, "@beta", m.beta, "@gamma", m.gamma,
		"@proj", filepath.Join(m.keys, "project_a"),
	)

	return m
}

type menuCase struct {
	name    string
	working []string // keys the push probe reports can push
	input   string
	alias   string // the remote's own key, when it has one
	agent   string // what the agent lists, when one is usable
	rc      string
	keys    []string
	says    []string
	silent  []string
	counts  map[string]int
}

func (m *menuWorld) menu(c menuCase) (string, string, []string) {
	m.t.Helper()

	var working []string
	for _, w := range c.working {
		working = append(working, m.replacer.Replace(w))
	}

	extra := []string{
		"MENU_HOME=" + m.home,
		"MENU_WORKING=" + strings.Join(working, "\n"),
		"MENU_INPUT=" + c.input,
		"STUB_ALIAS_KEY=" + m.replacer.Replace(c.alias),
		"STUB_AGENT_LIST=" + m.replacer.Replace(c.agent),
	}

	got := m.run(sshMenuCall, extra)

	out, tail, found := strings.Cut(got.stdout, menuMarker)
	if !found {
		m.t.Fatalf("the menu script never reached its end: %q (stderr %q)", got.stdout, got.stderr)
	}

	lines := strings.Split(strings.TrimRight(tail, "\n"), "\n")

	var keys []string

	for _, line := range lines[1:] {
		if line != "" {
			keys = append(keys, line)
		}
	}

	return out, strings.TrimPrefix(lines[0], "rc="), keys
}

func TestTheKeyMenu(t *testing.T) {
	t.Parallel()

	m := newMenuWorld(t)

	for _, c := range []menuCase{
		{
			name: "one key can push: only it is listed, and ENTER takes it", working: []string{"@beta"}, input: "\n",
			keys: []string{"@beta"}, silent: []string{"@alpha", "@gamma", "Available identities:"},
			says: []string{
				"Identities with push access to this remote:", "  0) Continue without SSH key (git push will NOT work)",
				"  a) Show every identity (2 more, not confirmed to push here)", "Press ENTER to accept the default (1).",
				"--ssh-key <path>",
			},
			counts: map[string]int{"← default": 1},
		},
		{name: "one key can push: 1 takes it", working: []string{"@beta"}, input: "1\n", keys: []string{"@beta"}},
		{
			name: "a lists every identity; a key that can push is taken without a question", working: []string{"@beta"},
			input: "a\n2\n", keys: []string{"@beta"}, says: []string{"@alpha"}, silent: []string{"Use it anyway"},
		},
		{
			name: "a key that cannot push is asked about: n re-prompts, y takes it", working: []string{"@beta"},
			input: "a\n1\nn\n1\ny\n", keys: []string{"@alpha"}, says: []string{"cannot push to this remote"},
		},
		{name: "ENTER at the question means no and the next pick is taken", working: []string{"@beta"}, input: "a\n3\n\n2\n", keys: []string{"@beta"}},
		{name: "0 in the short list is no key", working: []string{"@beta"}, input: "0\n"},
		{
			name: "an out-of-range or non-numeric pick re-prompts", working: []string{"@beta"}, input: "9\nx\n1\n",
			keys: []string{"@beta"}, says: []string{"Invalid selection"},
		},
		{
			name: "two keys can push: only those two are listed", working: []string{"@alpha", "@gamma"}, input: "2\n",
			keys: []string{"@gamma"}, silent: []string{"@beta"},
			says:   []string{"(1 more, not confirmed to push here)"},
			counts: map[string]int{"← default": 1},
		},
		{
			name: "no key can push: every identity is listed and taken without a question", input: "1\n",
			keys: []string{"@alpha"}, says: []string{"@gamma", "Available identities:", "  0) Continue without SSH key", "--ssh-key <path>"},
			silent: []string{
				"Use it anyway", "Identities with push access", "a) Show every identity", "more, not confirmed",
				"Press ENTER to accept the default", "← default",
			},
		},
		{name: "ENTER after a takes the key that can push, not the first listed", working: []string{"@beta"}, input: "a\n\n", keys: []string{"@beta"}},
		{
			name:  "a number too long to compare is invalid, never a silent pick",
			input: "99999999999999999999\n9223372036854775809\n1\n", keys: []string{"@alpha"},
			counts: map[string]int{"Invalid selection": 2},
		},
		{
			name: "three invalid picks end the menu with rc 1 and no key", working: []string{"@beta"}, input: "7\n8\n9\n1\n",
			rc: "1", says: []string{"Giving up after 3 invalid selections"},
		},
		{name: "closed input ends the menu with rc 1", working: []string{"@beta"}, rc: "1", says: []string{"Input closed"}},
		{
			name: "the remote's own key, never probed, is unchecked rather than unable to push", working: []string{"@beta"},
			alias: "@proj", input: "a\n1\ny\n", keys: []string{"@proj"},
			says: []string{"was not checked for push access"}, silent: []string{"cannot push to this remote"},
		},
		{
			name: "no key can push, the agent holds an account key: the agent is the default", agent: "@alphaL", input: "\n",
			keys: []string{"ssh-agent"}, says: []string{"already unlocked, no passphrase asked", "← default"},
		},
		{
			name: "only the key the agent holds is marked as also in the agent", agent: "@alphaL", input: "1\n",
			keys: []string{"@alpha"}, says: []string{"@alpha  (also in your ssh-agent, which asks no passphrase)"},
			silent: []string{"@beta  (also in your ssh-agent"},
		},
		{
			name: "an agent holding no account key gets no default and no unlocked claim", agent: "unrelated-fingerprint",
			input: "\n", rc: "1", says: []string{"No default available"}, silent: []string{"already unlocked"},
		},
		{
			name: "a verified pusher stays the default over an agent holding a different key", agent: "@alphaL",
			working: []string{"@beta"}, input: "\n", keys: []string{"@beta"}, silent: []string{"the session's ssh-agent"},
		},
		{
			name: "the agent holds the key that can push: listed beside it, saying it exposes every key", agent: "@betaL",
			working: []string{"@beta"}, input: "\n", keys: []string{"@beta"},
			says: []string{
				"the session's ssh-agent", "@beta  ✓ has push access to this remote  (also in your ssh-agent",
				"EVERY key the agent holds",
			},
		},
		{
			name: "an alias key that is also an account key is listed once with both marks", agent: "@betaL", alias: "@beta",
			working: []string{"@beta"}, input: "\n", keys: []string{"@beta"}, counts: map[string]int{") @beta": 1},
			says: []string{"the project remote's key", "✓ has push access to this remote", "(also in your ssh-agent"},
		},
		{
			name: "with no agent the alias-and-account key is listed once and is the default", alias: "@beta",
			working: []string{"@beta"}, input: "\n", keys: []string{"@beta"}, counts: map[string]int{") @beta": 1},
		},
		{
			name: "the agent beside a pusher it holds is taken without the cannot-push question", agent: "@betaL",
			working: []string{"@beta"}, input: "2\n", keys: []string{"ssh-agent"}, silent: []string{"Use it anyway"},
		},
		{
			name: "the remote's own key stays the default over an agent holding an account key", agent: "@alphaL",
			alias: "@proj", input: "\n", keys: []string{"@proj"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			m.t = t
			m.check(c)
		})
	}
}

func (m *menuWorld) check(c menuCase) {
	m.t.Helper()

	out, rc, keys := m.menu(c)

	wantRC := c.rc
	if wantRC == "" {
		wantRC = "0"
	}

	if rc != wantRC {
		m.t.Errorf("status %q, want %q\n%s", rc, wantRC, out)
	}

	var want []string
	for _, k := range c.keys {
		want = append(want, m.replacer.Replace(k))
	}

	if strings.Join(keys, "|") != strings.Join(want, "|") {
		m.t.Errorf("chose %q, want %q\n%s", keys, want, out)
	}

	for _, s := range c.says {
		if !strings.Contains(out, m.replacer.Replace(s)) {
			m.t.Errorf("the menu never says %q:\n%s", s, out)
		}
	}

	for _, s := range c.silent {
		if strings.Contains(out, m.replacer.Replace(s)) {
			m.t.Errorf("the menu says %q:\n%s", s, out)
		}
	}

	for s, n := range c.counts {
		if got := strings.Count(out, m.replacer.Replace(s)); got != n {
			m.t.Errorf("%q appears %d times, want %d:\n%s", s, got, n, out)
		}
	}
}

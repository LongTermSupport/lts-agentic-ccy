package ccylaunch

import (
	"strings"
	"testing"
)

// brokenRepo makes a repository whose config git cannot read, and stays in it.
const brokenRepo = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 91
git init -q "$2/repo" && cd "$2/repo" || exit 94
git config remote.origin.url git@github.com:o/r.git && printf '[broken\n' >>.git/config || exit 95
`

// aliasRepo makes a repository whose remote names an ssh alias, and stays in it.
const aliasRepo = `source "$1/lib/common-pure.bash" || exit 90
source "$1/lib/ssh-handling.bash" || exit 91
git init -q "$2/repo" && cd "$2/repo" || exit 94
git remote add origin git@gh-alias-a:o/r.git || exit 95
`

// A git or ssh that cannot answer once read as no remote, or as a host that is not GitHub, and
// that picks the key and the network (issue 250).
func TestGitAndSSHProbesThatCannotAnswerAreNotANo(t *testing.T) {
	t.Parallel()

	sshFails := []string{"STUB_SSH_G_FAIL=1"}

	cases := map[string]struct {
		script string
		env    []string
		rc     string
		said   string
	}{
		"the remote URL of a repository git cannot read": {
			brokenRepo + `get_project_remote_url .`, nil, "1", "bad config",
		},
		"the project's alias in a repository git cannot read": {
			brokenRepo + `detect_project_github_alias .`, nil, "2", "bad config",
		},
		"an alias ssh cannot resolve": {
			aliasRepo + `resolve_github_ssh_alias gh-alias-a`, sshFails, "2", "bad configuration",
		},
		"the project's alias when ssh cannot resolve it": {
			aliasRepo + `detect_project_github_alias .`, sshFails, "2", "bad configuration",
		},
		"the owner and repo behind an alias ssh cannot resolve": {
			aliasRepo + `parse_github_owner_repo git@gh-alias-a:o/r.git`, sshFails, "2", "bad configuration",
		},
		"the keys for a remote whose alias ssh cannot resolve": {
			aliasRepo + `probe_gh_keys_for_remote git@gh-alias-a:o/r.git`, sshFails, "1", "bad configuration",
		},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			w := newSSHWorld(t)

			res := w.run(c.script+"\nprintf 'rc=%s\\n' \"$?\"\n", c.env, w.scratch)

			if !strings.Contains(res.stdout, "rc="+c.rc+"\n") || !strings.Contains(res.stderr, c.said) {
				t.Errorf("want rc=%s and %q said: stdout %q, stderr %q", c.rc, c.said, res.stdout, res.stderr)
			}
		})
	}
}

// The network name a repository's remote gives is one of the names tried, so a repository git
// cannot read ends the judgement; it does not mean "no such network yet".
func TestNetworkExpectedNameOfARepositoryGitCannotReadIsNotJudged(t *testing.T) {
	t.Parallel()

	const asks = `git init -q "$2/repo" && cd "$2/repo" && printf '[broken\n' >>.git/config || exit 94
get_expected_network_name ""
printf 'rc=%s\n' "$?"
`

	w := newNetworkProbeWorld(t)

	res := w.run(networkProbeSetup+asks, nil, w.scratch)

	expectText(t, res.stdout+res.stderr, []string{"rc=2\n", "bad config"}, []string{"-network"})
}

// Without an origin, the remote taken is the first by name, as git remote lists them.
func TestTheProjectRemoteUrlWithoutOriginIsTheFirstByName(t *testing.T) {
	t.Parallel()

	for want, remotes := range map[string][]string{
		"git@github.com:o/alpha.git": {"zed=git@github.com:o/zed.git", "alpha=git@github.com:o/alpha.git"},
		"git@github.com:o/a.git":     {"a-b=git@github.com:o/a-b.git", "a=git@github.com:o/a.git"},
	} {
		got := projectRemote(t, remotes...)

		if got.code != 0 || got.stdout != want+"\n" {
			t.Errorf("got %q (exit %d, stderr %q), want %q", got.stdout, got.code, got.stderr, want)
		}
	}
}

package ccylaunch

import (
	"path/filepath"
	"strings"
	"testing"
)

// The two pure helpers the SSH-key probe uses (lib/ssh-handling.bash): which remote URL a project
// has, and which owner/repo a GitHub URL names. The probe script itself stays a host diagnostic in
// fedora-desktop (it needs the host's keys and live GitHub); these are what it relies on.

// An empty home keeps the alias fallback from reading the machine's ssh config.
const parseOwnerRepoScript = `HOME="$(mktemp -d)"
source "$1"
parse_github_owner_repo "$2"`

func parseOwnerRepo(t *testing.T, url string) bashResult {
	t.Helper()

	return runBash(t, parseOwnerRepoScript, filepath.Join(launcherDir(t), "lib", "ssh-handling.bash"), url)
}

func TestAGitHubUrlNamesItsOwnerAndRepo(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ url, want string }{
		"scp form":                  {"git@github.com:owner/repo.git", "owner/repo"},
		"scp form without .git":     {"git@github.com:owner/repo", "owner/repo"},
		"scp form with a key alias": {"git@github.com-work:owner/repo.git", "owner/repo"},
		"https":                     {"https://github.com/owner/repo.git", "owner/repo"},
		"http":                      {"http://github.com/owner/repo", "owner/repo"},
		"ssh url":                   {"ssh://git@github.com/owner/repo.git", "owner/repo"},
		"ssh url with a port":       {"ssh://git@github.com:22/owner/repo.git", "owner/repo"},
		"a repo name with dots":     {"git@github.com:owner/some.repo.git", "owner/some.repo"},
	} {
		t.Run(name, func(t *testing.T) {
			got := parseOwnerRepo(t, tc.url)

			if got.code != 0 || strings.TrimSuffix(got.stdout, "\n") != tc.want {
				t.Errorf("got %q (exit %d), want %q", got.stdout, got.code, tc.want)
			}
		})
	}
}

func TestAUrlThatIsNotGitHubNamesNothing(t *testing.T) {
	t.Parallel()

	for _, url := range []string{
		"https://gitlab.com/owner/repo.git",
		"git@gitlab.com:owner/repo.git",
		"/srv/git/repo.git",
		"",
	} {
		got := parseOwnerRepo(t, url)

		if got.code == 0 || got.stdout != "" {
			t.Errorf("%q: got %q (exit %d), want no owner/repo and a non-zero exit", url, got.stdout, got.code)
		}
	}
}

const remoteURLScript = `source "$1"
dir="$2"
shift 2
git init -q "$dir"
for r in "$@"; do git -C "$dir" remote add "${r%%=*}" "${r#*=}"; done
get_project_remote_url "$dir"`

func projectRemote(t *testing.T, remotes ...string) bashResult {
	t.Helper()

	args := append([]string{filepath.Join(launcherDir(t), "lib", "ssh-handling.bash"), t.TempDir()}, remotes...)

	return runBash(t, remoteURLScript, args...)
}

func TestTheProjectRemoteUrlIsOriginsOrTheFirstRemotes(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		remotes []string
		want    string
	}{
		"origin":                          {[]string{"origin=git@github.com:o/r.git"}, "git@github.com:o/r.git"},
		"origin wins over another remote": {[]string{"up=git@github.com:o/up.git", "origin=git@github.com:o/r.git"}, "git@github.com:o/r.git"},
		"no origin: the first remote":     {[]string{"fork=git@github.com:o/fork.git"}, "git@github.com:o/fork.git"},
		"no remote at all is no url":      {nil, ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := projectRemote(t, tc.remotes...)

			if got.code != 0 || strings.TrimSuffix(got.stdout, "\n") != tc.want {
				t.Errorf("got %q (exit %d, stderr %q), want %q", got.stdout, got.code, got.stderr, tc.want)
			}
		})
	}
}

// A path that is not a repository is no url and no error: callers assign it under set -e.
func TestAPathThatIsNoRepositoryHasNoRemoteUrlAndNoError(t *testing.T) {
	t.Parallel()

	script := `source "$1"
get_project_remote_url "$2"`

	got := runBash(t, script, filepath.Join(launcherDir(t), "lib", "ssh-handling.bash"), t.TempDir())

	if got.code != 0 || got.stdout != "" {
		t.Errorf("got %q (exit %d), want nothing and exit 0", got.stdout, got.code)
	}
}

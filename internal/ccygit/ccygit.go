// Package ccygit is the one place ccy builds its git: the kit's gitx trusts no remote by itself,
// so every ccy caller names the host's trusted-remotes list and ccy's own repositories here, once.
package ccygit

import (
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/gitx"
)

// TrustedRemotesFile is the host's list of remotes its logins may reach, one per line, written by
// the host's git provisioning.
const TrustedRemotesFile = "/etc/git-trusted-remotes"

// Own are the repositories ccy's remotes are trusted for with no list: ccy itself and the host
// provisioning repository, which kit v0.1.0 trusted unconditionally.
var Own = []string{"LongTermSupport/lts-agentic-ccy", "LongTermSupport/fedora-desktop"}

// New is gitx.New with the host's trusted-remotes list and ccy's own repositories.
func New(r execx.Runner) *gitx.Git {
	return gitx.New(r, gitx.TrustedRemotes(TrustedRemotesFile), gitx.OwnRepositories(Own...))
}

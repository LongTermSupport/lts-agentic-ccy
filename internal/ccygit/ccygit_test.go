package ccygit_test

import (
	"slices"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccygit"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Kit v0.4.0 trusts no remote by itself, so ccy names its trust here once. The mechanism (the gate
// on a fetch over ssh) is the kit's own test; what is ccy's is the data it names.
func TestCcyTrustsItsOwnRepositoryAndTheHostsList(t *testing.T) {
	t.Parallel()

	if !slices.Contains(ccygit.Own, "LongTermSupport/lts-agentic-ccy") {
		t.Errorf("ccy's own repository is not among the repositories it trusts: %v", ccygit.Own)
	}

	if ccygit.TrustedRemotesFile != "/etc/git-trusted-remotes" {
		t.Errorf("the host's trusted-remotes list is %q, which the host's git provisioning does not write", ccygit.TrustedRemotesFile)
	}

	if ccygit.New(&execx.Fake{}) == nil {
		t.Error("New returned no git")
	}
}

package netpolicy

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"slices"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatwall"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// modelHost is the one name a reader reaches. A closed network has no DNS, so the address is
// resolved on the host and pinned in the container.
const modelHost = "api.anthropic.com"

// isReader is whether the run options belong to a reader.
func isReader(opts []string) bool {
	for i := 0; i+1 < len(opts); i++ {
		if opts[i] == "--label" && opts[i+1] == seatwall.ReaderLabel {
			return true
		}
	}
	return slices.Contains(opts, "--label="+seatwall.ReaderLabel)
}

// modelAddr is the model service's IPv4 address inside its published ranges: an address
// outside them would be refused by the closed rules.
func (a App) modelAddr(ctx context.Context) (netip.Addr, error) {
	addrs, err := a.Resolve(ctx, modelHost)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("%s did not resolve on the host: %w", modelHost, err)
	}
	for _, addr := range addrs {
		if addr.Is4() && slices.ContainsFunc(modelRanges(), func(p netip.Prefix) bool { return p.Contains(addr) }) {
			return addr, nil
		}
	}
	return netip.Addr{}, fmt.Errorf("%s resolves to %v, none of them an IPv4 address in the model service's published ranges", modelHost, addrs)
}

// closed is a reader's launch: under the closed network, or not at all. The owner's list and
// its off switch are not read, and the context a worker is given is left out.
func (a App) closed(ctx context.Context, l launch, dir string) term.ExitCode {
	refuse := func(err error) term.ExitCode {
		return a.fail("ccy: network policy: " + err.Error() + ". A reader starts only under its closed network, so the session was not started.")
	}
	if l.docker {
		return refuse(errors.New("the Docker engine runs containers as root, where ccy cannot hold a policy without root"))
	}
	if _, err := a.LookPath("nft"); err != nil {
		return refuse(fmt.Errorf("could not use nft on the host: %w", err))
	}
	if _, err := a.projectNetworks(ctx, optionNetworks(l.opts)); err != nil {
		return refuse(err)
	}
	addr, err := a.modelAddr(ctx)
	if err != nil {
		return refuse(err)
	}
	args := slices.Concat([]string{"create"}, l.opts,
		[]string{"--add-host", modelHost + ":" + addr.String(), "-e", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", l.image}, l.cmd)
	if _, err := a.createHeld(ctx, l, Inputs{Closed: true}, dir, Context{State: Enforced}, args); err != nil {
		return refuse(err)
	}
	a.say("✓ Closed network held in " + l.name + "'s own network namespace: the model service alone.\n")
	return a.foreground(execx.Cmd{Name: podman, Args: AttachArgs(l.name)})
}

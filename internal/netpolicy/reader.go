package netpolicy

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatwall"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// modelHost is the one name a reader reaches. A closed network has no DNS, so the address is
// resolved on the host and pinned in the container.
const modelHost = "api.anthropic.com"

// readerDir holds one host file for each checkout that has a reader; no container sees it.
func readerDir(home string) string {
	return filepath.Join(home, ".config", "claude-yolo", "reader")
}

// readerFile is the host file that names the checkout's socket folder.
func readerFile(home, checkout string) string {
	return filepath.Join(readerDir(home), checkoutKey(checkout))
}

// folderIn is the socket folder a reader file names, empty where there is none.
func folderIn(file string) (string, error) {
	text, err := os.ReadFile(filepath.Clean(file))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", file, err)
	}
	folder := strings.TrimSpace(string(text))
	if folder != "" && (!filepath.IsAbs(folder) || filepath.Clean(folder) != folder || folder == "/" || strings.ContainsAny(folder, ":,\n")) {
		return "", fmt.Errorf("%s does not name one folder by a plain absolute path", file)
	}
	return folder, nil
}

// readerMount gives a reader its socket folder and its secret, by name, and keeps every other
// launch from mounting the socket folder of any checkout's reader.
func (a App) readerMount(opts []string) ([]string, error) {
	if !seatwall.IsReader(opts) {
		return opts, a.noSocketFolder(opts)
	}
	folder, err := folderIn(readerFile(a.Getenv("HOME"), a.Dir))
	if err != nil {
		return nil, err
	}
	if folder == "" {
		return nil, fmt.Errorf("no socket folder is declared for a reader of this checkout in %s", readerFile(a.Getenv("HOME"), a.Dir))
	}
	args, name := seatwall.ReaderArgs(folder)
	if a.Getenv(name) == "" {
		return nil, fmt.Errorf("%s is not set in the host shell", name)
	}
	return slices.Concat(opts, args), nil
}

// socketFolders is the socket folder of every checkout that declares one.
func (a App) socketFolders() ([]string, error) {
	dir := readerDir(a.Getenv("HOME"))
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", dir, err)
	}
	var folders []string
	for _, entry := range entries {
		folder, err := folderIn(filepath.Join(dir, entry.Name()))
		if err != nil {
			return nil, err
		}
		if folder != "" {
			folders = append(folders, folder)
		}
	}
	return folders, nil
}

// noSocketFolder refuses options that would give a container a reader's socket folder.
func (a App) noSocketFolder(opts []string) error {
	folders, err := a.socketFolders()
	if err != nil || len(folders) == 0 {
		return err
	}
	sources, copies := seatwall.Mounts(opts, a.Dir)
	if copies {
		return errors.New("--volumes-from copies another container's mounts, which can hold a reader's socket folder")
	}
	for _, folder := range folders {
		target, err := resolved(folder)
		if err != nil {
			return err
		}
		for _, source := range sources {
			shown, err := resolved(source)
			if err != nil {
				return err
			}
			if seatwall.Overlaps(shown, target) {
				return fmt.Errorf("the mount of %s shows the reader's socket folder %s", source, folder)
			}
		}
	}
	return nil
}

// resolved is p with its links followed, or p itself where nothing is there yet.
func resolved(p string) (string, error) {
	target, err := filepath.EvalSymlinks(p)
	if errors.Is(err, os.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return "", fmt.Errorf("resolving %s: %w", p, err)
	}
	return target, nil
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

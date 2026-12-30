package netpolicy

import (
	"context"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatwall"
)

const modelName = "api.anthropic.com"

// readerWorld is a host that resolves the model service, with the owner's list off: a reader's
// network is closed all the same.
func readerWorld(t *testing.T) *world {
	t.Helper()
	w := newWorld(t)
	w.exit = 75
	w.env[AllowVar] = "off"
	w.names[modelName] = []netip.Addr{netip.MustParseAddr("2607:6bc0::10"), netip.MustParseAddr("160.79.104.10")}
	return w
}

func readerArgs(engine string) []string {
	return launchArgs(engine, []string{"--label", seatwall.ReaderLabel, "--network", "podman", "-v", "/home/x/project-B:/workspace:z"}, "claude")
}

func TestAReaderStartsUnderTheClosedNetwork(t *testing.T) {
	w := readerWorld(t)
	w.run(75, readerArgs("podman")...)
	create := w.call("podman create")
	for _, want := range []string{modelName + ":160.79.104.10", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "label=type:ccy_reader_t"} {
		if !slices.Contains(create.Args, want) {
			t.Errorf("the reader's create lacks %s: %s", want, create.Line())
		}
	}
	if promptOf(create) != "" || strings.Contains(create.Line(), ContextPath) {
		t.Errorf("a reader is given the policy context: %s", create.Line())
	}
	if rules := w.call("podman unshare nsenter -t 4242 -n nft -f -"); rules.Stdin == nil {
		t.Error("no ruleset was applied")
	}
	w.call("FG podman start --attach")
}

func TestAReaderThatCannotBeHeldDoesNotStart(t *testing.T) {
	for name, set := range map[string]func(*world) []string{
		"no nft": func(w *world) []string {
			w.noNft = true
			return readerArgs("podman")
		},
		"docker": func(*world) []string { return readerArgs("docker") },
		"the model name does not resolve": func(w *world) []string {
			delete(w.names, modelName)
			return readerArgs("podman")
		},
		"the model name resolves outside the published ranges": func(w *world) []string {
			w.names[modelName] = []netip.Addr{netip.MustParseAddr("198.51.100.5")}
			return readerArgs("podman")
		},
		"the host's network": func(*world) []string {
			return launchArgs("podman", []string{"--label", seatwall.ReaderLabel, "--network", "host"}, "claude")
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := readerWorld(t)
			args := set(w)
			if got := w.app(args...).Run(context.Background()); got == 0 || got == 75 {
				t.Fatalf("the reader started (exit %d)", got)
			}
			if len(w.fake.Foregrounds()) != 0 || slices.ContainsFunc(w.lines(), func(l string) bool { return strings.HasPrefix(l, "podman create") }) {
				t.Errorf("a container was made: %v", w.lines())
			}
			if strings.Contains(w.stderr.String(), AllowVar+"=off") {
				t.Errorf("the refusal offers a way round: %s", w.stderr.String())
			}
		})
	}
}

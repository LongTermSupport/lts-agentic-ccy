package ccylaunch

// Compose services and networking on the non-interactive path (F34, Plan 00009): the mechanism of
// the desktop's network management without its negotiation. The project declares what it needs
// in its checkout, and nothing is guessed or asked.
//
//   - F34. `.claude/ccy/ci-compose.yml`, when present, is the project's services, and
//     `.claude/ccy/ci-network` then names, on one line, the network they put the job on: its
//     absence, or a network the services did not create, is exit 78 naming the file or the
//     network. Services are started compose-first, before the job, so the network is known
//     before the run. Services already running are the caller's: they are used and never torn
//     down. Services this run started are torn down after the job, and a teardown that fails is
//     said on stderr and never replaces the job's exit status.
import (
	"bytes"
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/checkoutpin"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/engine"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const (
	ciComposeFile = "ci-compose.yml"
	ciNetworkFile = "ci-network"
)

// services is what the project declared and what this run did about it.
type services struct {
	words   []string // the compose command: program, then its leading arguments
	file    string
	network string
	started bool
}

// ciServices starts the declared services, or returns none declared.
func (f Front) ciServices(ctx context.Context, eng engine.Engine) (services, term.ExitCode) {
	var s services

	s.file = f.at(filepath.Join(".claude", "ccy", ciComposeFile))
	// Read through the checkout's os.Root: a container writes this tree, and a link it left
	// must not lead the read out of it.
	_, declared, err := checkoutpin.ReadFile(f.root(), ".claude/ccy/"+ciComposeFile)
	if err != nil {
		return s, f.fail("ccy: " + s.file + " cannot be looked at: " + err.Error())
	}

	if !declared {
		return services{}, term.ExitOK
	}

	netFile := f.at(filepath.Join(".claude", "ccy", ciNetworkFile))

	text, present, err := checkoutpin.ReadFile(f.root(), ".claude/ccy/"+ciNetworkFile)
	if err != nil || !present {
		return s, f.failWith(term.ExitConfig, "ccy: "+ciComposeFile+" is declared, so "+netFile+" must name its network on one line")
	}

	if s.network = strings.TrimSpace(string(text)); s.network == "" || strings.ContainsAny(s.network, " \t\n") {
		return s, f.failWith(term.ExitConfig, "ccy: "+netFile+" must hold one network name")
	}

	if s.words = composeWords(eng.Kind()); len(s.words) == 0 {
		return s, f.failWith(term.ExitConfig, "ccy: no compose tool is known for the engine")
	}

	if _, err = f.LookPath(s.words[0]); err != nil {
		return s, f.failWith(term.ExitConfig, "ccy: "+ciComposeFile+" is declared but "+s.words[0]+" is not on PATH")
	}

	if err = eng.RequireRootless(ctx); err != nil {
		return s, f.fail("ccy: " + err.Error())
	}

	running, err := f.compose(ctx, s, "ps", "-q")
	if err != nil {
		return s, f.fail("ccy: could not tell whether the declared services run: " + err.Error())
	}

	if len(bytes.TrimSpace(running)) == 0 {
		s.started = true // up may leave some started, so a failed up is torn down too

		if _, err = f.compose(ctx, s, "up", "-d"); err != nil {
			f.teardown(ctx, s)

			return s, f.fail("ccy: the declared services did not start: " + err.Error())
		}
	}

	networks, err := eng.Networks(ctx)
	if err != nil {
		f.teardown(ctx, s)

		return s, f.fail("ccy: could not list the engine's networks: " + err.Error())
	}

	if !slices.Contains(networks, s.network) {
		f.teardown(ctx, s)

		return s, f.failWith(term.ExitConfig, "ccy: the services did not create the network "+s.network+" that "+netFile+" names")
	}

	return s, term.ExitOK
}

// composeWords is the compose tool of an engine, as the desktop's start-compose step picks it.
func composeWords(kind engine.Kind) []string {
	switch kind {
	case engine.Podman:
		return []string{"podman-compose"}
	case engine.Docker:
		return []string{"docker", "compose"}
	}

	return nil
}

func (f Front) compose(ctx context.Context, s services, verb ...string) ([]byte, error) {
	args := slices.Concat(s.words[1:], []string{"-f", s.file}, verb)
	res, err := f.Runner.Run(ctx, execx.Cmd{Name: s.words[0], Args: args, Dir: filepath.Dir(s.file)})
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w: %s", s.words[0], strings.Join(verb, " "), err, strings.TrimSpace(string(res.Stderr)))
	}

	return res.Stdout, nil
}

// teardown stops the services this run started. Its failure is said and never returned: the job's
// exit status is ccy's.
func (f Front) teardown(ctx context.Context, s services) {
	if !s.started {
		return
	}

	if _, err := f.compose(ctx, s, "down"); err != nil {
		f.failWith(term.ExitFailure, "ccy: teardown of the declared services failed (the job's exit status stands): "+err.Error())
	}
}

package ccylaunch

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/engine"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/sessprobe"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// F35, --list-unattended ENGINE [FILTER...]: of the running containers the filters select, the
// names of those made with a TTY for which no client process is left (no `run`, `start`,
// `attach` or network policy launch names them), one a line on stdout, exit 0. A client started
// with --latest names no container that can be told, so then none is listed, said on stderr. A
// listing, an inspect or a process table that could not be read is exit 1 with its cause.

const (
	listUnattendedFlag = "--list-unattended"
	unattendedUsage    = "usage: claude-yolo " + listUnattendedFlag + " ENGINE [FILTER...]\n"
)

// listUnattended is F35.
func (f Front) listUnattended(ctx context.Context) term.ExitCode {
	if len(f.Args) < 2 {
		return f.usage(unattendedUsage)
	}
	names, err := f.unattended(ctx, f.Args[1], f.Args[2:])
	if err != nil {
		return f.fail("ccy: the containers without a terminal could not be found: " + strings.TrimSpace(err.Error()))
	}
	var p term.Printer
	for _, name := range names {
		p.Print(f.Stdout, name+"\n")
	}
	if err := p.Err(); err != nil {
		return f.fail("ccy: could not write the answer: " + err.Error())
	}
	return term.ExitOK
}

func (f Front) unattended(ctx context.Context, kind string, filters []string) ([]string, error) {
	eng, err := engine.New(engine.Kind(kind), f.Runner)
	if err != nil {
		return nil, err
	}
	names, err := eng.Containers(ctx, engine.ContainerQuery{Filters: filters})
	if err != nil || len(names) == 0 {
		return nil, err
	}
	// Read after the listing: a container listed already has its client running.
	table, err := sessprobe.ProcessTable(ctx, f.Runner)
	if err != nil {
		return nil, fmt.Errorf("the process table: %s: %w", strings.TrimSpace(table), err)
	}
	procs, err := sessprobe.ParseProcs(table)
	if err != nil {
		return nil, err
	}
	clients := sessprobe.TerminalClients(procs, kind)
	if clients.Latest {
		var p term.Printer
		p.Print(f.Stderr, "ccy: a "+kind+" client was started with --latest, which names no container that can be told now, so none is called without a terminal.\n")
		return nil, p.Err()
	}

	var unattended []string
	for _, name := range names {
		terminal, id, inspectErr := eng.Terminal(ctx, name)
		if inspectErr != nil {
			// A container can exit between the listing and here: only one still listed is the
			// engine failing.
			still, err := eng.Containers(ctx, engine.ContainerQuery{Filters: []string{"name=^" + regexp.QuoteMeta(name) + "$"}})
			if err != nil {
				return nil, err
			}
			if slices.Contains(still, name) {
				return nil, inspectErr
			}
			continue
		}
		attended := slices.ContainsFunc(clients.Targets, func(target string) bool {
			return target == name || strings.HasPrefix(id, target)
		})
		if terminal && !attended {
			unattended = append(unattended, name)
		}
	}
	return unattended, nil
}

// Command ccy-ssh-alias, installed as _ccy-ssh-alias (a name only programs call), serves the
// launcher's --ssh-alias flag: `key ALIAS` prints the key file an ssh-config alias binds to
// GitHub, and `compose [--project ALIAS] [--selinux] --keys KEY...` prints the container's ssh
// stanzas (base64) and known_hosts pins, tab separated, with each alias's stanza after the ones
// the launch already has in SSH_CONFIG_EXTRA_B64 and SSH_KNOWN_HOSTS_PINS. The aliases are
// CCY_SSH_ALIASES, space separated. See internal/sshalias.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/sshalias"
	"github.com/LongTermSupport/lts-agentic-ccy/version"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

const (
	usage     = "usage: _ccy-ssh-alias key ALIAS | _ccy-ssh-alias compose [--project ALIAS] [--selinux] --keys KEY..."
	exitUsage = 64
	exitWrite = 74
)

func main() {
	if code, asked := version.Answer(os.Args[1:], os.Stdout, os.Stderr); asked {
		os.Exit(code)
	}
	os.Exit(run(os.Args[1:], os.Getenv, execx.OS{}, regularFile, os.Stdout, os.Stderr))
}

// regularFile is whether path is a file there: absent is false, and a path that cannot be looked
// at is the error, never "absent".
func regularFile(path string) (bool, error) {
	info, err := os.Stat(path)
	if fsx.Absent(err) {
		return false, nil
	}

	if err != nil {
		return false, err
	}

	return info.Mode().IsRegular(), nil
}

func run(args []string, getenv func(string) string, runner execx.Runner, exists func(string) (bool, error), out, errOut io.Writer) int {
	resolver := sshalias.Resolver{Run: runner, Home: getenv("HOME"), Exists: exists}
	switch {
	case len(args) == 2 && args[0] == "key":
		return key(resolver, args[1], out, errOut)
	case len(args) > 0 && args[0] == "compose":
		return compose(resolver, args[1:], getenv, out, errOut)
	}
	return fail(errOut, exitUsage, usage)
}

func key(resolver sshalias.Resolver, alias string, out, errOut io.Writer) int {
	one, err := resolver.Resolve(context.Background(), alias)
	if err != nil {
		return fail(errOut, 1, "--ssh-alias: "+err.Error())
	}
	if _, err := fmt.Fprintln(out, one.Key); err != nil {
		return fail(errOut, 1, err.Error())
	}
	return 0
}

func compose(resolver sshalias.Resolver, args []string, getenv func(string) string, out, errOut io.Writer) int {
	in := sshalias.Input{
		Aliases:      strings.Fields(getenv("CCY_SSH_ALIASES")),
		ExistingB64:  getenv("SSH_CONFIG_EXTRA_B64"),
		ExistingPins: strings.Fields(getenv("SSH_KNOWN_HOSTS_PINS")),
	}
	keys := false
	for i := 0; i < len(args); i++ {
		switch {
		case keys:
			in.Keys = append(in.Keys, args[i])
		case args[i] == "--keys":
			keys = true
		case args[i] == "--selinux":
			in.SELinux = true
		case args[i] == "--project" && i+1 < len(args):
			i++
			in.Project = args[i]
		default:
			return fail(errOut, exitUsage, usage)
		}
	}
	res, err := resolver.Compose(context.Background(), in)
	if err != nil {
		return fail(errOut, 1, "--ssh-alias: "+err.Error())
	}
	if _, err := fmt.Fprintf(out, "%s\t%s\n", res.B64, strings.Join(res.Pins, " ")); err != nil {
		return fail(errOut, 1, err.Error())
	}
	return 0
}

// fail says why on stderr and returns the exit code; a reason that cannot be written is exit 74,
// so the launcher still sees a failure.
func fail(errOut io.Writer, code int, message string) int {
	if _, err := fmt.Fprintln(errOut, "ccy-ssh-alias: "+message); err != nil {
		return exitWrite
	}
	return code
}

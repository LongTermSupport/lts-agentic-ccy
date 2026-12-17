// Package sshalias resolves the ssh-config aliases a launch names for GitHub deploy keys, and
// renders the Host stanzas the container needs so each alias reaches its own key and no other.
//
// An alias's name is whatever the provisioning chose, so it is never pattern-matched for meaning:
// `ssh -G` prints the effective host, port and identity files from the user's own configuration,
// and that is the only authority consulted. The alias is also an ssh argument and a line of the
// container's ssh config, so its spelling is restricted before anything uses it.
package sshalias

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Errors a caller tells apart: the first three each refuse a launch for one reason.
var (
	// ErrNotAnAlias means the host is empty or GitHub written literally.
	ErrNotAnAlias = errors.New("not an ssh-config alias")
	// ErrNotGitHub means the alias is bound to a host that is not GitHub.
	ErrNotGitHub = errors.New("alias is not bound to GitHub")
	// ErrNoKey means none of the alias's identity files exists on disk.
	ErrNoKey = errors.New("alias has no key on disk")
	// ErrBadPort means ssh reported a port that is not a plain number from 1 to 65535.
	ErrBadPort = errors.New("alias has a port that is not a number")
	// ErrBadName means the alias is spelled so it could be read as an ssh option or start
	// another line of the ssh config.
	ErrBadName = errors.New("alias is not a plain host name")
)

// Resolved is an alias that binds to GitHub with a key that exists.
type Resolved struct {
	Host     string // the alias as written
	Hostname string // github.com or ssh.github.com
	Port     string
	Key      string // the first identity file that exists, with ~ expanded
}

// Resolver asks ssh about an alias. Run and Exists are the seams a test fakes.
type Resolver struct {
	Run    execx.Runner
	Home   string
	Exists func(path string) (bool, error)
}

// Resolve answers for one alias or says why it cannot be used.
func (r Resolver) Resolve(ctx context.Context, alias string) (Resolved, error) {
	if alias == "" || strings.EqualFold(alias, "github.com") || strings.EqualFold(alias, "ssh.github.com") {
		return Resolved{}, fmt.Errorf("%q: %w", alias, ErrNotAnAlias)
	}
	if !plainName(alias) {
		return Resolved{}, fmt.Errorf("%q: %w", alias, ErrBadName)
	}
	cfg, err := r.config(ctx, alias)
	if err != nil {
		return Resolved{}, err
	}
	if cfg.hostname != "github.com" && cfg.hostname != "ssh.github.com" {
		return Resolved{}, fmt.Errorf("%s is bound to %q: %w", alias, cfg.hostname, ErrNotGitHub)
	}
	port := cfg.port
	if port == "" {
		port = "22"
	}
	if !validPort(port) {
		return Resolved{}, fmt.Errorf("%s: port %q is not a number from 1 to 65535: %w", alias, port, ErrBadPort)
	}
	// ssh -G lists the identity files every host is offered (the defaults, the user's own account
	// keys, and any named under Host *) beside the alias's own: only the alias's own are its key.
	offered, err := r.config(ctx, unmatchedHost)
	if err != nil {
		return Resolved{}, err
	}
	var declared []string
	for _, id := range cfg.identities {
		if slices.Contains(offered.identities, id) {
			continue
		}
		path := r.expand(id)
		declared = append(declared, path)
		found, existsErr := r.Exists(path)
		if existsErr != nil {
			return Resolved{}, fmt.Errorf("%s: cannot look at its IdentityFile %s: %w", alias, path, existsErr)
		}

		if found {
			return Resolved{Host: alias, Hostname: cfg.hostname, Port: port, Key: path}, nil
		}
	}
	return Resolved{}, fmt.Errorf("%s is bound to %s:%s but none of its IdentityFile entries exist on disk (%s): %w",
		alias, cfg.hostname, port, strings.Join(declared, " "), ErrNoKey)
}

// unmatchedHost is a name no Host stanza names (.invalid is reserved, so it resolves nowhere):
// ssh -G for it prints only what every host is offered.
const unmatchedHost = "ccy-no-such-alias.invalid"

// config is what ssh -G prints for host.
func (r Resolver) config(ctx context.Context, host string) (sshConfig, error) {
	res, err := r.Run.Run(ctx, execx.Cmd{Name: "ssh", Args: []string{"-G", "--", host}})
	if err != nil {
		return sshConfig{}, fmt.Errorf("ssh -G %s: %w", host, err)
	}
	if res.ExitCode != 0 {
		return sshConfig{}, fmt.Errorf("ssh -G %s exited %d: %s", host, res.ExitCode, strings.TrimSpace(string(res.Stderr)))
	}
	return parse(string(res.Stdout)), nil
}

// validPort is a decimal port from 1 to 65535 with no sign, space or leading zero: it goes into
// a config line and a known_hosts pin, which split on whitespace.
func validPort(port string) bool {
	n, err := strconv.Atoi(port)
	return err == nil && n >= 1 && n <= maxPort && strconv.Itoa(n) == port
}

const maxPort = 65535

// plainName admits letters, digits, dot, underscore and hyphen, and not a leading hyphen: what
// every real alias is, and nothing ssh reads as an option, a pattern, a comment or a second line.
func plainName(s string) bool {
	if s == "" || s[0] == '-' {
		return false
	}
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}

type sshConfig struct {
	hostname   string
	port       string
	identities []string
}

// parse reads the lines of `ssh -G`: the first hostname and port, every identity file in order.
func parse(out string) sshConfig {
	var c sshConfig
	for _, line := range strings.Split(out, "\n") {
		key, value, found := strings.Cut(strings.TrimSpace(line), " ")
		if !found {
			continue
		}
		switch key {
		case "hostname":
			if c.hostname == "" {
				c.hostname = value
			}
		case "port":
			if c.port == "" {
				c.port = value
			}
		case "identityfile":
			c.identities = append(c.identities, value)
		}
	}
	return c
}

// expand turns a leading ~ into the home directory, which ssh -G leaves as written.
func (r Resolver) expand(path string) string {
	switch {
	case path == "~":
		return r.Home
	case strings.HasPrefix(path, "~/"):
		return r.Home + "/" + strings.TrimPrefix(path, "~/")
	}
	return path
}

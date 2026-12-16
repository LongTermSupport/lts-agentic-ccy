// Package seatwall is the wall of a teamchat liaison seat: its checkout is mounted read-only and
// no write credential reaches its container (the liaison launch contract, item 6; issue 203).
// The seat's own tool guard denies writes, but a seat holding a credential could use it from
// outside the guard, so the launcher is what holds the wall, and refuses to start a seat whose
// run arguments get round it.
package seatwall

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
)

// Label marks a launch whose run arguments belong to a liaison seat; the teams launch prints it
// and Apply keys on it.
const Label = "ccy-duty=liaison"

const workspace = "/workspace"

const (
	flagVolume  = "--volume"
	flagMount   = "--mount"
	flagEnv     = "--env"
	flagEnvFile = "--env-file"
	flagLabel   = "--label"
	flagPriv    = "--privileged"
)

// valued is every option this package reads whose value is the next argument.
var valued = []string{flagVolume, flagMount, flagEnv, flagEnvFile, flagLabel}

// deniedEnv is every variable that hands a seat a way to write: a forge token, an ssh agent or
// key list, or a program git or ssh would ask for a password. CLAUDE_CODE_OAUTH_TOKEN is not
// here: it is the seat's own login, which cannot write to a checkout or a forge.
var deniedEnv = []string{
	"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN",
	"SSH_AUTH_SOCK", "SSH_KEY_PATHS", "GIT_ASKPASS", "SSH_ASKPASS", "GIT_SSH_COMMAND",
}

// deniedDests is every place the launcher puts a key, an agent or a password helper, as a
// directory or file and what is below it.
var deniedDests = []string{"/root/.ssh", "/run/ccy/ssh-agent", "/run/ccy/restore-askpass"}

// engineSockets are the sockets that start a container with any mount, so a write anywhere.
var engineSockets = []string{"docker.sock", "podman.sock"}

// option is one run option as the launcher wrote it: its canonical flag, its value and the
// arguments it was written in.
type option struct {
	flag, value string
	raw         []string
}

// take reads the option that starts at opts[i].
func take(opts []string, i int) option {
	arg := opts[i]
	if at := strings.Index(arg, "="); at > 0 && strings.HasPrefix(arg, "--") {
		return option{flag: arg[:at], value: arg[at+1:], raw: []string{arg}}
	}
	flag := arg
	switch {
	case arg == "-v":
		flag = flagVolume
	case arg == "-e":
		flag = flagEnv
	case strings.HasPrefix(arg, "-v"):
		return option{flag: flagVolume, value: arg[2:], raw: []string{arg}}
	case strings.HasPrefix(arg, "-e") && !strings.HasPrefix(arg, "--"):
		return option{flag: flagEnv, value: arg[2:], raw: []string{arg}}
	}
	if slices.Contains(valued, flag) && i+1 < len(opts) {
		return option{flag: flag, value: opts[i+1], raw: opts[i : i+2]}
	}
	return option{flag: flag, raw: []string{arg}}
}

// each calls fn for every option of opts, in order.
func each(opts []string, fn func(option)) {
	for i := 0; i < len(opts); {
		o := take(opts, i)
		i += len(o.raw)
		fn(o)
	}
}

// IsLiaison is whether opts carry Label.
func IsLiaison(opts []string) bool {
	found := false
	each(opts, func(o option) {
		found = found || (o.flag == flagLabel && o.value == Label)
	})
	return found
}

// Apply returns opts as they are for a launch that is not a liaison's. For a liaison's it
// makes the checkout mount read-only, removes every credential the launcher adds, and then
// verifies the result, refusing the launch when anything that could write is left.
func Apply(opts []string) ([]string, error) {
	if !IsLiaison(opts) {
		return opts, nil
	}
	out := make([]string, 0, len(opts))
	each(opts, func(o option) { out = append(out, rewrite(o)...) })
	if err := Verify(out); err != nil {
		return nil, err
	}
	return out, nil
}

// rewrite is the arguments option o becomes in a liaison launch.
func rewrite(o option) []string {
	switch o.flag {
	case flagVolume:
		parts := strings.SplitN(o.value, ":", 3)
		switch {
		case len(parts) < 2:
			return o.raw
		case deniedDest(parts[1]):
			return nil
		case parts[1] == workspace:
			return []string{"-v", readOnly(parts)}
		}
	case flagEnv:
		if slices.Contains(deniedEnv, envName(o.value)) {
			return nil
		}
	}
	return o.raw
}

// readOnly is a volume given as source:destination[:modes] with ro the only access mode.
func readOnly(parts []string) string {
	modes := []string{}
	if len(parts) == 3 {
		for _, m := range strings.Split(parts[2], ",") {
			if m != "rw" && m != "ro" && m != "" {
				modes = append(modes, m)
			}
		}
	}
	return parts[0] + ":" + parts[1] + ":" + strings.Join(append(modes, "ro"), ",")
}

// envName is the variable an -e value names, with or without a value.
func envName(value string) string {
	if at := strings.Index(value, "="); at >= 0 {
		return value[:at]
	}
	return value
}

func deniedDest(dest string) bool {
	return slices.ContainsFunc(deniedDests, func(d string) bool { return within(dest, d) })
}

// within is whether p is dir or below it.
func within(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, dir+"/")
}

func engineSocket(p string) bool {
	return slices.Contains(engineSockets, path.Base(p))
}

// Verify refuses opts that mount the checkout read-write or carry a credential, a key or agent
// mount, an engine socket, an env file or a privileged container.
func Verify(opts []string) error {
	var errs []error
	each(opts, func(o option) {
		if err := verify(o); err != nil {
			errs = append(errs, err)
		}
	})
	if len(errs) > 0 {
		return fmt.Errorf("a liaison seat's launch is refused: %w", errors.Join(errs...))
	}
	return nil
}

func verify(o option) error {
	switch o.flag {
	case flagVolume:
		parts := strings.SplitN(o.value, ":", 3)
		if len(parts) < 2 {
			return fmt.Errorf("the volume %q has no destination", o.value)
		}
		modes := []string{}
		if len(parts) == 3 {
			modes = strings.Split(parts[2], ",")
		}
		return verifyMount(parts[0], parts[1], slices.Contains(modes, "ro") && !slices.Contains(modes, "rw"))
	case flagMount:
		return verifyMountFields(o.value)
	case flagEnv:
		if slices.Contains(deniedEnv, envName(o.value)) {
			return fmt.Errorf("the variable %s is passed, and it could write", envName(o.value))
		}
	case flagEnvFile:
		return fmt.Errorf("the env file %s could pass any credential", o.value)
	case flagPriv:
		return errors.New("the container is privileged")
	}
	return nil
}

// verifyMountFields judges a --mount value (type=bind,source=...,destination=...,ro).
func verifyMountFields(value string) error {
	var src, dst string
	ro := false
	for _, f := range strings.Split(value, ",") {
		key, val := f, ""
		if at := strings.Index(f, "="); at >= 0 {
			key, val = f[:at], f[at+1:]
		}
		switch key {
		case "source", "src":
			src = val
		case "destination", "dst", "target":
			dst = val
		case "readonly", "ro":
			ro = val == "" || val == "true" || val == "1"
		case "rw":
			ro = false
		}
	}
	return verifyMount(src, dst, ro)
}

func verifyMount(src, dst string, ro bool) error {
	switch {
	case dst == "":
		return fmt.Errorf("the mount of %q has no destination the wall can judge", src)
	case deniedDest(dst):
		return fmt.Errorf("%s holds a key, an agent or a password helper", dst)
	case engineSocket(src) || engineSocket(dst):
		return fmt.Errorf("the engine socket in the mount of %q can start a container with any mount", src)
	case within(dst, workspace) && !ro:
		return fmt.Errorf("%s is mounted read-write, and a liaison seat never writes", dst)
	}
	return nil
}

// Package seatwall is the wall of a seat that must not write: a teamchat liaison (the liaison
// launch contract, item 6; issue 203) or a reader (issue 374). Its checkout is mounted read-only
// and no write credential reaches its container.
// The seat's own tool guard denies writes, but a seat holding a credential could use it from
// outside the guard, so the launcher is what holds the wall, and refuses to start a seat whose
// run arguments get round it.
//
// The wall is an allowlist. A liaison launch carries the options, mounts and variables the
// launcher emits for a seat and nothing else, so a new way to write is refused until someone
// names it here, and the ways the launcher adds a credential (a token, a key, an agent) are
// removed first.
package seatwall

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

// Label marks a launch whose run arguments belong to a liaison seat; the teams launch prints it
// and Apply keys on it.
const Label = "ccy-duty=liaison"

// ReaderLabel marks a launch that belongs to a reader: a seat that reads untrusted text, with no
// bus and no forge, one socket folder and its own SELinux type (issue 374).
const ReaderLabel = "ccy-duty=reader"

// SocketMount is where a reader finds the socket folder of the local service it works through.
// It is mounted read-only, which still lets a socket in it be connected to.
const SocketMount = "/run/ccy/reader-socket"

const (
	// readerType is the SELinux option a reader runs under; the host's policy defines the type.
	readerType   = "label=type:ccy_reader_t"
	flagSecurity = "--security-opt"
)

// profile is what one duty's launch may carry beyond the options every walled launch may.
type profile struct {
	duty string
	// mounts is every destination the launch mounts, and whether it must be read-only.
	mounts   map[string]bool
	envNames []string
}

// profileOf is the profile the labels of opts select, the liaison's where they name none.
func profileOf(opts []string) profile {
	if hasLabel(opts, ReaderLabel) {
		return profile{duty: "reader", mounts: readerMounts, envNames: readerEnv}
	}
	return profile{duty: "liaison", mounts: liaisonMounts, envNames: liaisonEnv}
}

// ModeVar tells the image to start as a read-only seat: no forge token, and the agent's state
// beside the checkout instead of in it (the entrypoint's TOKEN-CHECK, GH-LOGIN and STATE-DIR).
const ModeVar = "CCY_READONLY_SEAT=1"

const (
	workspace    = "/workspace"
	configImport = "/tmp/claude-config-import"
	flagVolume   = "--volume"
	flagEnv      = "--env"
	flagLabel    = "--label"
)

// valueFlags are the options a seat's launch carries that take a value, and boolFlags the ones
// that do not. The volume and env options are judged on their values.
var (
	valueFlags = []string{
		"--name", flagLabel, "-w", "--workdir", "--network", "--stop-timeout", "--pids-limit",
		"--memory", "--memory-reservation", "--cgroup-parent", "--pull",
	}
	boolFlags = []string{"--rm", "-it", "-i", "-t"}
	// strippedFlags take a value and are removed from a liaison launch, which needs no GPU and
	// no relaxed SELinux: a launch with one of them for any other value is refused.
	strippedFlags = []string{"--device", flagSecurity}
)

// desktopEnv is the display variables the launcher passes on a host with a desktop; a seat that
// reads and reports needs none, and the socket they name is removed with them.
var desktopEnv = []string{"WAYLAND_DISPLAY", "XDG_RUNTIME_DIR", "DISPLAY"}

// envLocalDest is where the launcher mounts a copy of the project's ccy.env.local over the file.
const envLocalDest = "/workspace/.claude/ccy/ccy.env.local"

// modeName is the variable of ModeVar.
const modeName = "CCY_READONLY_SEAT"

// The checkout and the configuration import are read-only. A liaison's own seat directory is
// where it keeps its keeper state and the agent's state, so it is writable; a reader keeps no
// state, and its agent's is in the container's own layer.
var (
	liaisonMounts = map[string]bool{
		workspace:                    true,
		configImport:                 true,
		paths.SessionSeatMount:       false,
		paths.SessionMembershipMount: true,
	}
	readerMounts = map[string]bool{workspace: true, configImport: true, SocketMount: true}
)

// deniedEnv is every variable that hands a seat a way to write, or that the launcher passes
// only to set one up: a forge token, an ssh agent or key list and its configuration, a program
// git or ssh would ask for a password, a provider key. Apply removes them; Verify refuses them.
var deniedEnv = []string{
	"GH_TOKEN", "GITHUB_TOKEN", "GH_ENTERPRISE_TOKEN", "GITHUB_ENTERPRISE_TOKEN",
	"SSH_AUTH_SOCK", "SSH_KEY_PATHS", "SSH_AGENT_FORWARDED", "SSH_CONFIG_EXTRA_B64",
	"SSH_KNOWN_HOSTS_PINS", "GITHUB_SSH_443", "GIT_ASKPASS", "SSH_ASKPASS", "GIT_SSH_COMMAND",
	"OPENROUTER_API_KEY",
}

// liaisonEnv or readerEnv, and envPrefixes, are every variable a walled launch passes.
// CLAUDE_CODE_OAUTH_TOKEN (under CLAUDE_CODE_) is the seat's own login, which cannot write to a
// checkout or a forge.
var (
	commonEnv = []string{
		"COLORTERM", "DEBUG_MODE", "DEBUG_ENTRYPOINT", "FORCE_COLOR", "MAX_THINKING_TOKENS",
		"ANTHROPIC_MODEL", "TERM", "TZ",
	}
	liaisonEnv  = append([]string{"GITHUB_USERNAME", "PINGBUS_MEMBERSHIP", "TEAMCHAT_MEMBERSHIP"}, commonEnv...)
	readerEnv   = append([]string{"MAIL_ADAPTER_READER_TOKEN"}, commonEnv...)
	envPrefixes = []string{"CCY_", "CLAUDE_CODE_"}
)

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
	case strings.HasPrefix(arg, "-e"):
		return option{flag: flagEnv, value: arg[2:], raw: []string{arg}}
	}
	takesValue := flag == flagVolume || flag == flagEnv || slices.Contains(valueFlags, flag) || slices.Contains(strippedFlags, flag)
	if takesValue && i+1 < len(opts) {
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
func IsLiaison(opts []string) bool { return hasLabel(opts, Label) }

// ReaderArgs is the options that give a reader the socket folder and its secret, and the name
// the secret is passed by.
func ReaderArgs(folder string) ([]string, string) {
	name := readerEnv[0]
	return []string{"-v", folder + ":" + SocketMount + ":ro", "-e", name}, name
}

// groupedVolume is -v behind other short flags of the engine, as in -itv.
var groupedVolume = regexp.MustCompile(`^-[ditPq]+v(.*)$`)

// Mounts is the host paths the mounts in opts name, a relative one taken from base as the
// engine takes it, and whether opts copy another container's mounts.
func Mounts(opts []string, base string) (sources []string, copies bool) {
	for i := range opts {
		o := mountOption(opts, i)
		copies = copies || o.flag == "--volumes-from"
		for _, source := range named(o) {
			if !strings.HasPrefix(source, ".") && !strings.Contains(source, "/") {
				continue // the name of a volume, not a path
			}
			if !path.IsAbs(source) {
				source = path.Join(base, source)
			}
			sources = append(sources, path.Clean(source))
		}
	}
	return sources, copies
}

// mountOption is the option that starts at opts[i], with a grouped -v read as one and a value
// that stands as the next word taken from there.
func mountOption(opts []string, i int) option {
	o := take(opts, i)
	if m := groupedVolume.FindStringSubmatch(opts[i]); m != nil {
		o = option{flag: flagVolume, value: m[1], raw: []string{opts[i]}}
	}
	if len(o.raw) == 1 && o.value == "" && i+1 < len(opts) {
		o.value = opts[i+1]
	}
	return o
}

// named is what the value of a volume or a mount option gives as its source.
func named(o option) []string {
	var sources []string
	switch o.flag {
	case flagVolume:
		if source, _, found := strings.Cut(strings.TrimPrefix(o.value, "="), ":"); found {
			sources = append(sources, source)
		}
	case "--mount":
		for _, field := range strings.Split(o.value, ",") {
			if key, source, _ := strings.Cut(field, "="); key == "source" || key == "src" {
				sources = append(sources, source)
			}
		}
	}
	return sources
}

// Overlaps is whether one of two clean paths is the other or holds it.
func Overlaps(a, b string) bool { return within(a, b) || within(b, a) }

// IsReader is whether opts carry ReaderLabel.
func IsReader(opts []string) bool { return hasLabel(opts, ReaderLabel) }

func hasLabel(opts []string, label string) bool {
	found := false
	each(opts, func(o option) {
		found = found || (o.flag == flagLabel && o.value == label)
	})
	return found
}

// Apply returns opts as they are for a launch that is neither a liaison's nor a reader's. For
// one of those it makes the checkout mount read-only, removes every credential the launcher
// adds, names the read-only mode to the image (and a reader's SELinux type to the engine), and
// then verifies the result, refusing the launch when anything outside the profile is left.
func Apply(opts []string) ([]string, error) {
	reader := hasLabel(opts, ReaderLabel)
	if !reader && !IsLiaison(opts) {
		return opts, nil
	}
	out := make([]string, 0, len(opts)+4)
	each(opts, func(o option) { out = append(out, rewrite(o)...) })
	out = append(out, "-e", ModeVar)
	if reader {
		out = append(out, flagSecurity, readerType)
	}
	if err := Verify(out); err != nil {
		return nil, err
	}
	return out, nil
}

// rewrite is the arguments option o becomes in a walled launch.
func rewrite(o option) []string {
	switch o.flag {
	case flagVolume:
		parts := strings.SplitN(o.value, ":", 3)
		switch {
		case len(parts) < 2:
			return o.raw
		case removedDest(path.Clean(parts[1])):
			return nil
		case path.Clean(parts[1]) == workspace:
			return []string{"-v", readOnly(parts)}
		}
	case flagEnv:
		if name := envName(o.value); slices.Contains(deniedEnv, name) || slices.Contains(desktopEnv, name) {
			return nil
		}
	case "--device":
		return nil
	case flagSecurity:
		if o.value == "label=disable" {
			return nil
		}
	}
	return o.raw
}

// removedDest is a destination Apply drops: a key, an agent or a password helper, the project's
// env copy, and the display sockets a desktop host adds.
func removedDest(dest string) bool {
	return deniedDest(dest) || dest == envLocalDest || dest == "/tmp/.X11-unix" || strings.HasPrefix(path.Base(dest), "wayland-")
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
	return p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

func engineSocket(p string) bool {
	return slices.Contains(engineSockets, path.Base(p))
}

// readOnlyMode is whether the access modes of a volume (its third part) make it read-only.
func readOnlyMode(parts []string) bool {
	if len(parts) < 3 {
		return false
	}
	modes := strings.Split(parts[2], ",")
	return slices.Contains(modes, "ro") && !slices.Contains(modes, "rw")
}

// Verify refuses opts that carry anything but what their profile allows: the checkout
// read-only, no credential, key or agent, no engine socket, no other mount of or above the
// checkout, no option or variable outside the lists above, the read-only mode, and for a
// reader its SELinux type and no liaison label.
func Verify(opts []string) error {
	var errs []error
	p := profileOf(opts)
	checkout, modeSet, typeSet := "", false, false
	each(opts, func(o option) {
		typeSet = typeSet || (o.flag == flagSecurity && o.value == readerType)
		parts := strings.SplitN(o.value, ":", 3)
		if o.flag == flagVolume && len(parts) >= 2 && path.Clean(parts[1]) == workspace {
			checkout = path.Clean(parts[0])
		}
		modeSet = modeSet || (o.flag == flagEnv && o.value == ModeVar)
	})
	each(opts, func(o option) {
		if err := verify(p, o, checkout); err != nil {
			errs = append(errs, err)
		}
	})
	if !modeSet {
		errs = append(errs, errors.New("the read-only mode "+ModeVar+" is not passed, so the image would not start as a read-only seat"))
	}
	if hasLabel(opts, ReaderLabel) {
		if !typeSet {
			errs = append(errs, errors.New("the SELinux option "+readerType+" is not passed"))
		}
		if IsLiaison(opts) {
			errs = append(errs, errors.New("the launch carries both "+Label+" and "+ReaderLabel))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("a %s seat's launch is refused: %w", p.duty, errors.Join(errs...))
	}
	return nil
}

func verify(p profile, o option, checkout string) error {
	switch {
	case o.flag == flagVolume:
		return verifyVolume(p, o.value, checkout)
	case o.flag == flagEnv:
		return verifyEnv(p, o.value)
	case o.flag == flagSecurity && o.value == readerType && p.duty == "reader":
		return nil
	case slices.Contains(valueFlags, o.flag) || slices.Contains(boolFlags, o.flag):
		return nil
	}
	return fmt.Errorf("the option %q is not one a %s seat's launch carries", strings.Join(o.raw, " "), p.duty)
}

func verifyVolume(p profile, value, checkout string) error {
	parts := strings.SplitN(value, ":", 3)
	if len(parts) < 2 {
		return fmt.Errorf("the volume %q has no destination", value)
	}
	src, dst := path.Clean(parts[0]), path.Clean(parts[1])
	mustBeReadOnly, known := p.mounts[dst]
	switch {
	case !path.IsAbs(parts[0]):
		return fmt.Errorf("the source %q of a mount is not an absolute path, so what it shows cannot be judged", parts[0])
	case deniedDest(dst):
		return fmt.Errorf("%s holds a key, an agent or a password helper", dst)
	case engineSocket(src) || engineSocket(dst):
		return fmt.Errorf("the engine socket in the mount of %q can start a container with any mount", src)
	case !known:
		return fmt.Errorf("the mount of %q at %s is not one a %s seat's launch carries", src, dst, p.duty)
	case dst == SocketMount && (len(parts) < 3 || parts[2] != "ro"):
		return fmt.Errorf("%s must be mounted ro and nothing else: it is never relabelled", dst)
	case mustBeReadOnly && !readOnlyMode(parts):
		return fmt.Errorf("%s is mounted read-write, and a %s seat never writes there", dst, p.duty)
	case dst != workspace && checkout != "" && (within(src, checkout) || within(checkout, src)):
		return fmt.Errorf("the mount of %q at %s shows the checkout %s", src, dst, checkout)
	}
	return nil
}

func verifyEnv(p profile, value string) error {
	name := envName(value)
	switch {
	// The reader's one secret is passed by name, so its value is in no argument list and no file.
	case name == "MAIL_ADAPTER_READER_TOKEN" && value != name:
		return fmt.Errorf("the variable %s is passed with a value, and is passed by name only", name)
	case name == modeName && value != ModeVar:
		return fmt.Errorf("the variable %s is passed as %q, not %q", modeName, value, ModeVar)
	case slices.Contains(deniedEnv, name):
		return fmt.Errorf("the variable %s is passed, and it could write", name)
	case slices.Contains(p.envNames, name),
		slices.ContainsFunc(envPrefixes, func(prefix string) bool { return strings.HasPrefix(name, prefix) }):
		return nil
	}
	return fmt.Errorf("the variable %q is not one a %s seat's launch passes", name, p.duty)
}

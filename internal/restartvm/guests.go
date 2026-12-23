package restartvm

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// ReachMethod is how the host gets a command into an LXC guest.
type ReachMethod string

const (
	// ReachLXCAttach runs it through lxc-attach as the declared user; the host's own tool does
	// this as root, and the guest's name is its container's.
	ReachLXCAttach ReachMethod = "lxc-attach"
	// ReachSSH runs it over ssh, with no terminal, to the declared target.
	ReachSSH ReachMethod = "ssh"
)

// Guest is one LXC guest the operator declared, and how to reach it. The host cannot discover
// which guests carry sessions: the operator names them, so a guest left out is never touched.
type Guest struct {
	Name   string
	Method ReachMethod
	// Target is the user lxc-attach runs the command as, or the destination ssh connects to.
	Target string
}

// plainWord is a name or target that no shell or ssh option parser can read as anything else.
var plainWord = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.@:-]{0,127}$`)

// ParseGuests reads the declaration: one guest a line as "<name> lxc-attach <user>" or
// "<name> ssh <target>", with blank lines and # comment lines ignored. A line it cannot place
// refuses the whole declaration, naming the line, so a guest is never silently left out of a
// restart.
func ParseGuests(text string) ([]Guest, error) {
	var guests []Guest
	seen := map[string]bool{}
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		guest, err := parseGuestLine(line)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}
		if seen[guest.Name] {
			return nil, fmt.Errorf("line %d: guest %s is declared twice", i+1, guest.Name)
		}
		seen[guest.Name] = true
		guests = append(guests, guest)
	}
	return guests, nil
}

func parseGuestLine(line string) (Guest, error) {
	words := strings.Fields(line)
	if len(words) != 3 {
		return Guest{}, fmt.Errorf("%q is not <name> <lxc-attach|ssh> <target>", line)
	}
	guest := Guest{Name: words[0], Method: ReachMethod(words[1]), Target: words[2]}
	if guest.Method != ReachLXCAttach && guest.Method != ReachSSH {
		return Guest{}, fmt.Errorf("%q: the way to reach a guest is lxc-attach or ssh, not %q", line, words[1])
	}
	if !plainWord.MatchString(guest.Name) {
		return Guest{}, fmt.Errorf("%q: %q is not a plain guest name", line, guest.Name)
	}
	if !plainWord.MatchString(guest.Target) {
		return Guest{}, fmt.Errorf("%q: %q is not a plain user or ssh destination", line, guest.Target)
	}
	return guest, nil
}

// Command is argv run inside the guest by its method. Every word of argv is one the host built
// itself (a verb, a number), never operator text, so ssh handing the words to a remote shell
// changes nothing. ssh asks for no terminal and never a password: a restart has none to give.
func (g Guest) Command(argv []string) execx.Cmd {
	if g.Method == ReachSSH {
		args := append([]string{"-T", "-o", "BatchMode=yes", g.Target, "--"}, argv...)
		return execx.Cmd{Name: "ssh", Args: args}
	}
	args := append([]string{"-n", g.Name, "--", "runuser", "-u", g.Target, "--"}, argv...)
	return execx.Cmd{Name: "lxc-attach", Args: args}
}

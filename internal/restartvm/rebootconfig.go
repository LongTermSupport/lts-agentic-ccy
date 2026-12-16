package restartvm

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Window is one declared stretch of the machine's own timers a reboot must stay out of: a
// systemd calendar expression says when it starts, Duration how long it runs, and Margin how far
// either side of it a reboot also keeps clear. The expression is the timer's own, copied from it,
// so the host never parses a calendar of its own.
type Window struct {
	Name     string
	Calendar string
	Duration time.Duration
	Margin   time.Duration
}

// RebootConfig is what the operator declares about rebooting this machine: the windows to keep
// out of and, only when the machine cannot reboot itself, the outside command that does.
type RebootConfig struct {
	Windows []Window
	// Hook is the declared outside command, program first, or nil for the in-VM route. It is never
	// guessed: no hook declared means the in-VM route and nothing else.
	Hook []string
	// BusyPaths each block the reboot while the path exists: a sweep's lock, a maintenance
	// holder's file. BusyCommands each block it while the command exits 0 (a drain in force).
	// Nothing is hard-coded: what holds a reboot off is the operator's to name.
	BusyPaths    []string
	BusyCommands [][]string
	// WantedPaths say a reboot is wanted while they exist (a reboot-required flag). They are
	// shown and never refuse a reboot.
	WantedPaths []string
	// NoNotice turns the going-down warning to the sessions' projects off. It is on unless the
	// operator declares otherwise, and NoticeMinutes is what it says (0: the run's own default).
	NoNotice      bool
	NoticeMinutes int
	noticeSeen    bool
}

// maxNoticeMinutes is the longest warning the notify verb itself accepts, a week.
const maxNoticeMinutes = 7 * 24 * 60

// ParseRebootConfig reads the declaration, one directive a line, blank lines and # comments
// ignored:
//
//	window <name> | <systemd calendar expression> | <duration> [| <margin>]
//	hook <absolute program> [words...]
//	notice <minutes>|off
//
// A line it cannot place refuses the whole declaration, naming the line: a window left out would
// be a reboot into a timer's run.
func ParseRebootConfig(text string) (RebootConfig, error) {
	var cfg RebootConfig
	seen := map[string]bool{}
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if err := cfg.take(line, seen); err != nil {
			return RebootConfig{}, fmt.Errorf("line %d: %w", i+1, err)
		}
	}
	return cfg, nil
}

func (c *RebootConfig) take(line string, seen map[string]bool) error {
	directive, rest, hasWords := strings.Cut(line, " ")
	switch directive {
	case "window":
		if !hasWords {
			return errors.New("a window needs <name> | <calendar> | <duration>")
		}
		w, err := parseWindow(rest)
		if err != nil {
			return err
		}
		if seen[w.Name] {
			return fmt.Errorf("window %s is declared twice", w.Name)
		}
		seen[w.Name] = true
		c.Windows = append(c.Windows, w)
	case "hook":
		if c.Hook != nil {
			return errors.New("more than one hook is declared")
		}
		words := strings.Fields(rest)
		if !hasWords || len(words) == 0 || !strings.HasPrefix(words[0], "/") {
			return fmt.Errorf("a hook is an absolute program path and its words, not %q", rest)
		}
		c.Hook = words
	case "busy-path", "wanted-path":
		path, err := absolutePath(directive, rest, hasWords)
		if err != nil {
			return err
		}
		if directive == "busy-path" {
			c.BusyPaths = append(c.BusyPaths, path)
		} else {
			c.WantedPaths = append(c.WantedPaths, path)
		}
	case "busy-command":
		words := strings.Fields(rest)
		if !hasWords || len(words) == 0 || !strings.HasPrefix(words[0], "/") {
			return fmt.Errorf("a busy-command is an absolute program path and its words, not %q", rest)
		}
		c.BusyCommands = append(c.BusyCommands, words)
	case "notice":
		return c.takeNotice(rest, hasWords)
	default:
		return fmt.Errorf("%q is not window, hook, notice, busy-path, busy-command or wanted-path", directive)
	}
	return nil
}

// takeNotice reads "notice <minutes>" or "notice off", once.
func (c *RebootConfig) takeNotice(rest string, hasWords bool) error {
	if c.noticeSeen {
		return errors.New("notice is declared twice")
	}
	words := strings.Fields(rest)
	if !hasWords || len(words) != 1 {
		return fmt.Errorf("notice is <minutes> or off, not %q", rest)
	}
	c.noticeSeen = true
	if words[0] == "off" {
		c.NoNotice = true
		return nil
	}
	minutes, err := strconv.Atoi(words[0])
	if err != nil || minutes < 1 || minutes > maxNoticeMinutes {
		return fmt.Errorf("notice is a whole number of minutes from 1 to %d, or off, not %q", maxNoticeMinutes, words[0])
	}
	c.NoticeMinutes = minutes
	return nil
}

// absolutePath is the one absolute path a directive names.
func absolutePath(directive, rest string, hasWords bool) (string, error) {
	words := strings.Fields(rest)
	if !hasWords || len(words) != 1 || !strings.HasPrefix(words[0], "/") {
		return "", fmt.Errorf("%s is one absolute path, not %q", directive, rest)
	}
	return words[0], nil
}

func parseWindow(rest string) (Window, error) {
	fields := strings.Split(rest, "|")
	if len(fields) < 3 || len(fields) > 4 {
		return Window{}, fmt.Errorf("a window is <name> | <calendar> | <duration> [| <margin>], not %q", rest)
	}
	for i := range fields {
		fields[i] = strings.TrimSpace(fields[i])
	}
	w := Window{Name: fields[0], Calendar: fields[1]}
	if w.Name == "" || strings.ContainsAny(w.Name, " \t") {
		return Window{}, fmt.Errorf("%q is not a window name", w.Name)
	}
	if w.Calendar == "" || strings.HasPrefix(w.Calendar, "-") {
		return Window{}, fmt.Errorf("window %s: %q is not a calendar expression systemd-analyze reads as one", w.Name, w.Calendar)
	}
	duration, err := time.ParseDuration(fields[2])
	if err != nil || duration <= 0 {
		return Window{}, fmt.Errorf("window %s: %q is not a positive duration", w.Name, fields[2])
	}
	w.Duration = duration
	if len(fields) == 4 {
		margin, err := time.ParseDuration(fields[3])
		if err != nil || margin < 0 {
			return Window{}, fmt.Errorf("window %s: %q is not a margin of zero or more", w.Name, fields[3])
		}
		w.Margin = margin
	}
	return w, nil
}

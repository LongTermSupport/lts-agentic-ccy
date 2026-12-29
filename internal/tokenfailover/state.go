package tokenfailover

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/flock"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// defaultHold is how long a used-up token with no reset time is noted out of usage.
const defaultHold = 5 * 3600

// state is the failover's own directory, ~/.local/state/ccy/token-failover (C1), shared with the
// older tool so a retire-then-install hands state over: the paths and the formats are its.
type state struct{ dir string }

func (s state) path(parts ...string) string {
	return filepath.Join(append([]string{s.dir}, parts...)...)
}

// ensure makes the directory and its folders, private to the user.
func (s state) ensure() error {
	for _, dir := range []string{s.dir, s.path("exhausted"), s.path("cooldown"), s.path("moved"), s.path("waiting"), s.path("alerted"), s.path("uncompacted")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("cannot make %s: %w", dir, err)
		}
	}

	return nil
}

// heldLock is the run's exclusive lock.
type heldLock struct{ lock *flock.Lock }

// lock takes the lock file with flock, so the older tool and this one cannot run at once (E6).
func (s state) lock() (*heldLock, error) {
	file, err := rootfs.OpenFile(s.path("lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("cannot open the lock %s: %w", s.path("lock"), err)
	}

	held, err := flock.Take(file, syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("another run holds the lock %s: %w", s.path("lock"), err), file.Close())
	}

	return &heldLock{lock: held}, nil
}

// release gives the lock up.
func (l *heldLock) release() error {
	return l.lock.Release()
}

func (s state) read(path string) ([]byte, bool, error) {
	data, err := rootfs.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, fmt.Errorf("read %s: %w", path, err)
	}

	return data, true, nil
}

func (s state) remove(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", path, err)
	}

	return nil
}

// exhaustedUntil is the epoch a token is noted out of usage until, and whether that is still
// ahead of at.
func (s state) exhaustedUntil(token string, at int64) (int64, bool, error) {
	data, found, err := s.read(s.path("exhausted", token))
	if err != nil || !found {
		return 0, false, err
	}

	until, parseErr := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if parseErr != nil {
		return 0, false, fmt.Errorf("%s is not one epoch line: %w", s.path("exhausted", token), parseErr)
	}

	return until, until > at, nil
}

// isHeld is whether a token is noted out of usage at the time at.
func (s state) isHeld(token string, at int64) (bool, error) {
	_, held, err := s.exhaustedUntil(token, at)

	return held, err
}

// noteExhausted notes a token out of usage until its reset, or for five hours when reset is 0;
// that default hold never shortens a later time already noted (E9).
func (s state) noteExhausted(token string, reset, at int64) error {
	until := reset

	if reset == 0 {
		until = at + defaultHold

		if noted, _, err := s.exhaustedUntil(token, at); err != nil {
			return err
		} else if noted > until {
			until = noted
		}
	}

	return rootfs.WriteFile(s.path("exhausted", token), []byte(strconv.FormatInt(until, 10)+"\n"), 0o600)
}

// cooldown is a limited session's wait before it is moved (E16).
type cooldown struct {
	created string
	first   int64
	jitter  int64
}

func (s state) cooldown(session string) (cooldown, bool, error) {
	data, found, err := s.read(s.path("cooldown", session))
	if err != nil || !found {
		return cooldown{}, false, err
	}

	fields := strings.Fields(string(data))
	if len(fields) != 3 {
		return cooldown{}, false, fmt.Errorf("%s is not '<created> <first seen> <jitter>'", s.path("cooldown", session))
	}

	first, firstErr := strconv.ParseInt(fields[1], 10, 64)
	jitter, jitterErr := strconv.ParseInt(fields[2], 10, 64)

	if err := errors.Join(firstErr, jitterErr); err != nil {
		return cooldown{}, false, fmt.Errorf("%s is not '<created> <first seen> <jitter>': %w", s.path("cooldown", session), err)
	}

	return cooldown{created: fields[0], first: first, jitter: jitter}, true, nil
}

func (s state) setCooldown(session string, c cooldown) error {
	text := fmt.Sprintf("%s %d %d\n", c.created, c.first, c.jitter)

	return rootfs.WriteFile(s.path("cooldown", session), []byte(text), 0o600)
}

func (s state) clearCooldown(session string) error { return s.remove(s.path("cooldown", session)) }

// waiting is the epoch a session with no token to move to waits until, and whether it waits.
func (s state) waiting(session string) (int64, bool, error) {
	data, found, err := s.read(s.path("waiting", session))
	if err != nil || !found {
		return 0, false, err
	}

	until, parseErr := strconv.ParseInt(strings.TrimSpace(string(data)), 10, 64)
	if parseErr != nil {
		return 0, false, fmt.Errorf("%s is not one epoch line: %w", s.path("waiting", session), parseErr)
	}

	return until, true, nil
}

func (s state) setWaiting(session string, until int64) error {
	return rootfs.WriteFile(s.path("waiting", session), []byte(strconv.FormatInt(until, 10)+"\n"), 0o600)
}

// clearWaiting ends a session's episode: the wait for a reset and the mark that its message went.
func (s state) clearWaiting(session string) error {
	return errors.Join(s.remove(s.path("waiting", session)), s.remove(s.path("alerted", session)))
}

func (s state) alerted(session string) (bool, error) {
	_, found, err := s.read(s.path("alerted", session))

	return found, err
}

func (s state) setAlerted(session string) error {
	return rootfs.WriteFile(s.path("alerted", session), []byte("1\n"), 0o600)
}

// moved is the copy of a session's record kept across a move (E17).
func (s state) moved(session string) ([]byte, bool, error) {
	return s.read(s.path("moved", session))
}

func (s state) keepMoved(session string, record []byte) error {
	return rootfs.WriteFile(s.path("moved", session), record, 0o600)
}

func (s state) dropMoved(session string) error { return s.remove(s.path("moved", session)) }

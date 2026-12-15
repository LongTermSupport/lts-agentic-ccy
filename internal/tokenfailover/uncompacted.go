package tokenfailover

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// UncompactedSession is a session the failover is keeping on its token because it could not be
// compacted first: still running, its record untouched, and tried again every run. Since is when
// the failover first could not. Only names and a reason, never a token value.
type UncompactedSession struct {
	Session string
	Token   string
	Reason  string
	Since   int64
}

// uncompactedPath is the failover's record of one such session.
func (s state) uncompactedPath(session string) string { return s.path("uncompacted", session) }

// setUncompacted records the session, keeping the time it was first recorded.
func (s state) setUncompacted(session, token, reason string, at int64) error {
	since := at

	data, found, err := s.read(s.uncompactedPath(session))
	if err != nil {
		return err
	}

	if found {
		old, parseErr := parseUncompacted(session, string(data))
		if parseErr != nil {
			return parseErr
		}

		since = old.Since
	}

	line := fmt.Sprintf("%d %s %s\n", since, token, strings.Join(strings.Fields(reason), " "))

	return rootfs.WriteFile(s.uncompactedPath(session), []byte(line), 0o600)
}

// clearUncompacted forgets the session's record; none is not an error.
func (s state) clearUncompacted(session string) error { return s.remove(s.uncompactedPath(session)) }

// parseUncompacted reads '<epoch> <token> <reason>'.
func parseUncompacted(session, text string) (UncompactedSession, error) {
	fields := strings.Fields(text)
	if len(fields) < 2 {
		return UncompactedSession{}, fmt.Errorf("the record of %s is not '<epoch> <token> <reason>'", session)
	}

	epoch, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil {
		return UncompactedSession{}, fmt.Errorf("the record of %s is not '<epoch> <token> <reason>': %w", session, err)
	}

	return UncompactedSession{Session: session, Token: fields[1], Reason: strings.Join(fields[2:], " "), Since: epoch}, nil
}

// Uncompacted lists the sessions the failover could not compact, from the state beside the session
// registry the caller names. A host the failover never ran on has none; a record that cannot be
// read is an error, never an empty list.
func Uncompacted(registryDir string) ([]UncompactedSession, error) {
	dir := state{dir: filepath.Join(filepath.Dir(registryDir), "token-failover")}.path("uncompacted")

	folder, err := rootfs.Open(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return []UncompactedSession{}, nil
	}

	if err != nil {
		return nil, fmt.Errorf("the failover's uncompacted sessions: %w", err)
	}

	entries, readErr := folder.ReadDir(-1)

	if closeErr := errors.Join(readErr, folder.Close()); closeErr != nil {
		return nil, fmt.Errorf("the failover's uncompacted sessions: %w", closeErr)
	}

	out := []UncompactedSession{}

	for _, entry := range entries {
		data, readFileErr := rootfs.ReadFile(filepath.Join(dir, entry.Name()))
		if readFileErr != nil {
			return nil, fmt.Errorf("the failover's uncompacted sessions: %w", readFileErr)
		}

		one, parseErr := parseUncompacted(entry.Name(), string(data))
		if parseErr != nil {
			return nil, parseErr
		}

		out = append(out, one)
	}

	slices.SortFunc(out, func(a, b UncompactedSession) int { return strings.Compare(a.Session, b.Session) })

	return out, nil
}

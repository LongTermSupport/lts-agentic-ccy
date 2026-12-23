package screenwatch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// FileStamp is the heartbeat as a file: the time of the last sample cycle, which whatever
// supervises the detector reads to know it is running.
type FileStamp struct {
	Path string
}

// Stamp writes the time of this cycle, by a rename so a reader never sees half of it.
func (s FileStamp) Stamp(now time.Time) error {
	dir := filepath.Dir(s.Path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("the heartbeat directory %s could not be made: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.Path)+".tmp")
	if err != nil {
		return fmt.Errorf("the heartbeat could not be written: %w", err)
	}
	_, werr := tmp.WriteString(now.UTC().Format(time.RFC3339) + "\n")
	cerr := tmp.Close()
	if err := firstError(werr, cerr); err != nil {
		return fmt.Errorf("the heartbeat could not be written: %w", err)
	}
	if err := os.Rename(tmp.Name(), s.Path); err != nil {
		return fmt.Errorf("the heartbeat could not be put in place: %w", err)
	}
	return nil
}

// Age is how long before now the last cycle ran. A heartbeat that is missing or unreadable is an
// error: a detector that never ran must not read as one that ran just now.
func (s FileStamp) Age(now time.Time) (time.Duration, error) {
	raw, err := os.ReadFile(s.Path)
	if err != nil {
		return 0, fmt.Errorf("the heartbeat cannot be read, so the detector is not known to run: %w", err)
	}
	last, err := time.Parse(time.RFC3339, strings.TrimSpace(string(raw)))
	if err != nil {
		return 0, fmt.Errorf("the heartbeat %s is not a time: %w", s.Path, err)
	}
	return now.Sub(last), nil
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

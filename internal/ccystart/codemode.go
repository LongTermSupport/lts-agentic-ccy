package ccystart

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Code Mode is Claude Code's experimental mode in which a session runs JavaScript that makes its
// tool calls. A session whose environment enables it stops at a confirmation screen the first
// time ("No, start without it" / "Yes, turn on Code Mode"), which nobody answers in an
// unattended start or restore. Claude Code 2.1.337 records the "Yes" in its global config as the
// two keys below (read from its binary: the code that saves the answer sets both, and the screen
// is skipped when they are set; the official Code Mode page says only that the answer is saved
// in ~/.claude.json). A session that starts with both set goes on without the screen.
const (
	codeModeAcceptedKey     = "codeModeCaveatsAcceptedV1"
	codeModeAutoAcceptedKey = "codeModeAutoModeCaveatAcceptedV1"
	codeModeOn              = "1"
	privateFileMode         = 0o600
	privateDirMode          = 0o750
)

// codeModeEnabled says whether the session's environment enables Code Mode: the shell's value
// when it has one, since an off value there beats the settings, else the user settings' env block.
func (s *start) codeModeEnabled() (bool, error) {
	if v, set := s.Env(envCodeMode); set && v != "" {
		return v == codeModeOn, nil
	}

	if s.Paths.UserSettings == "" {
		return false, nil
	}

	raw, err := os.ReadFile(s.Paths.UserSettings)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("cannot read the user settings %s to see whether Code Mode is on: %w", s.Paths.UserSettings, err)
	}

	var settings struct {
		Env map[string]any `json:"env"`
	}
	if err := json.Unmarshal(raw, &settings); err != nil {
		return false, fmt.Errorf("the user settings %s are not JSON, so whether Code Mode is on cannot be told: %w", s.Paths.UserSettings, err)
	}

	// The value is a string in a settings file by convention; a number is read the same way.
	return fmt.Sprint(settings.Env[envCodeMode]) == codeModeOn, nil
}

// codeMode records the owner's Code Mode confirmation in the global config for a session that
// enables Code Mode, so the session starts without waiting on a screen. Every other key in the
// file is kept. A config that cannot be read or written refuses the start: a session that would
// wait on the screen for ever is a worse outcome than one that says why it did not start.
func (s *start) codeMode() error {
	on, err := s.codeModeEnabled()
	if err != nil {
		s.sayf("✗ CCY: %v\n", err)

		return errRefused
	}

	if !on {
		return nil
	}

	if err := s.acceptCodeMode(); err != nil {
		s.sayf("✗ CCY: Code Mode is on for this session but its confirmation could not be recorded in %s, "+
			"so the session would wait for an answer nobody gives: %v\n", s.Paths.GlobalConfig, err)

		return errRefused
	}

	return nil
}

func (s *start) acceptCodeMode() error {
	config := map[string]json.RawMessage{}

	raw, err := os.ReadFile(s.Paths.GlobalConfig)

	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return err
	default:
		if err := json.Unmarshal(raw, &config); err != nil {
			return fmt.Errorf("it is not a JSON object: %w", err)
		}
	}

	config[codeModeAcceptedKey] = json.RawMessage("true")
	config[codeModeAutoAcceptedKey] = json.RawMessage("true")

	out, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return err
	}

	return writeWhole(s.Paths.GlobalConfig, append(out, '\n'))
}

// writeWhole replaces the file with body, private to the user, written whole and renamed into
// place so a reader never sees half of it.
func writeWhole(path string, body []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, privateDirMode); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".*")
	if err != nil {
		return err
	}

	_, werr := tmp.Write(body)
	cerr := tmp.Close()

	if err := errors.Join(werr, cerr, os.Chmod(tmp.Name(), privateFileMode)); err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}

	if err := os.Rename(tmp.Name(), path); err != nil {
		return errors.Join(err, os.Remove(tmp.Name()))
	}

	return nil
}

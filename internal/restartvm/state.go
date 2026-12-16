package restartvm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

// stateVersion is the one layout of the state file this code writes and reads.
const stateVersion = 1

// stateFile is what is kept across the reboot: the rows the wind-down left, so the post-boot
// half can finish the table of the whole run.
type stateFile struct {
	Version int   `json:"version"`
	Rows    []Row `json:"rows"`
}

// EncodeState is the rows as the state file's bytes. No rows is no state: there is nothing to
// resume, and a file saying so would only be read back as a restart that never began.
func EncodeState(rows []Row) ([]byte, error) {
	if len(rows) == 0 {
		return nil, errors.New("state file: no session to resume")
	}
	if err := checkRows(rows); err != nil {
		return nil, err
	}
	return json.Marshal(stateFile{Version: stateVersion, Rows: rows})
}

// DecodeState reads a state file strictly. A file from another layout, with a field it does not
// know, with a session twice or with trailing data is refused, never guessed at: the reboot has
// happened by then, and a wrong table would hide a session that is not back.
func DecodeState(data []byte) ([]Row, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var file stateFile
	if err := dec.Decode(&file); err != nil {
		return nil, fmt.Errorf("state file: cannot be read: %w", err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("state file: has data after the state")
	}
	if file.Version != stateVersion {
		return nil, fmt.Errorf("state file: version %d is not the version %d this code reads", file.Version, stateVersion)
	}
	if len(file.Rows) == 0 {
		return nil, errors.New("state file: holds no session to resume")
	}
	if err := checkRows(file.Rows); err != nil {
		return nil, err
	}
	return file.Rows, nil
}

// checkRows refuses a row list a state file must never hold.
func checkRows(rows []Row) error {
	seen := make(map[string]bool, len(rows))
	for _, row := range rows {
		switch {
		case row.Session == "":
			return errors.New("state file: a row has an empty session id")
		case row.Kind != Container && row.Kind != LXC:
			return fmt.Errorf("state file: session %s has the kind %q, which is not a kind", row.Session, row.Kind)
		case seen[row.Session]:
			return fmt.Errorf("state file: session %s is there twice", row.Session)
		}
		seen[row.Session] = true
	}
	return nil
}

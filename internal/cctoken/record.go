package cctoken

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/tokens"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// recorder is the command that writes a session's record, from ccy's own tools.
const recorder = "ccy-sessions"

// record is K8: the name of the token file a person chose goes into the session's restore record.
// The file is never opened: its name is all that is read, so its value cannot reach a command, a
// record or a message. A name that starts as a value is refused without being repeated.
func (a *App) record(args []string) error {
	if len(args) != 2 {
		return fmt.Errorf("%w: record takes a session's name and a token file", errUsage)
	}
	name, err := chosenName(args[1])
	if err != nil {
		return err
	}
	res, runErr := a.Runner.Run(context.Background(), execx.Cmd{Name: recorder, Args: []string{"record-token", args[0], name}})
	var p term.Printer
	p.Print(a.Stderr, string(res.Stdout)+string(res.Stderr))
	if p.Err() != nil {
		return p.Err()
	}
	if runErr != nil {
		return fmt.Errorf("the token chosen could not be recorded (%w): this seat will not start again by itself after a reboot", runErr)
	}
	return nil
}

// chosenName is the token's name the dated pool file path names, or why it names none.
func chosenName(path string) (string, error) {
	file, ok := tokens.ParseFileName(filepath.Base(path))
	if !ok || !file.Dated {
		return "", errors.New("the file given is not a dated pool token file (NAME.YYYY-MM-DD.token), so no token name is recorded")
	}
	if err := tokens.ValidName(file.Name); err != nil {
		return "", fmt.Errorf("the file given holds no token name: %w", err)
	}
	return file.Name, nil
}

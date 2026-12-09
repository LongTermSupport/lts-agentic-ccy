// Package ccylaunch holds a non-interactive path (ci.go) that must never wait on a person.
package ccylaunch

import (
	"bufio"
	"io"
	"os"
)

// Front is a run with an input stream, as the real one has.
type Front struct {
	Stdin  io.Reader
	Stdout io.Writer
}

func askOS() string {
	r := bufio.NewReader(os.Stdin) // want `waits on input`
	line, err := r.ReadString('\n')
	if err != nil {
		return ""
	}

	return line
}

func (f Front) askField() ([]byte, error) {
	return io.ReadAll(f.Stdin) // want `waits on input`
}

// answer writes only: the output stream is not a prompt.
func (f Front) answer() error {
	_, err := f.Stdout.Write([]byte("done\n"))

	return err
}

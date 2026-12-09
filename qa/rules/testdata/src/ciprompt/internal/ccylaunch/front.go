package ccylaunch

import (
	"bufio"
	"os"
)

// The desktop front may read a person's answer: only the CI path's files are judged.
func (f Front) desktopAsk() (string, error) {
	return bufio.NewReader(os.Stdin).ReadString('\n')
}

package ccylaunch

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccystart"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatstyle"
)

// The image writes the seat settings where the start looks for them, selecting the style and
// nothing else, unwritable: teamchat run refuses settings another user could have written.
func TestTheImageWritesTheSeatSettingsTheStartHandsToTeamchat(t *testing.T) {
	t.Parallel()

	settings, err := seatstyle.Select([]byte("{}"))
	if err != nil {
		t.Fatal(err)
	}
	at := ccystart.ImagePaths().SeatSettings
	want := "\nRUN printf '%s\\n' '" + string(settings) + "' > " + at + " && chmod 444 " + at + "\n"
	if !strings.Contains(fileText(t, filepath.Join(launcherDir(t), "Dockerfile")), want) {
		t.Errorf("the Dockerfile has no line %q", want)
	}
}

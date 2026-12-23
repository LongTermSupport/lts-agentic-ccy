package seatwall_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatwall"
)

const recorded = "../ccylaunch/difftest/testdata/golden"

// recordedSessionLaunches is the run options of every session launch the launcher's recorded
// runs hold: the lines of a recording's calls that start the ccy container, cut at the image.
func recordedSessionLaunches(t *testing.T) [][]string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(recorded, "*.txt"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no recorded launches in %s: %v", recorded, err)
	}
	var launches [][]string
	for _, file := range files {
		text, readErr := os.ReadFile(filepath.Clean(file))
		if readErr != nil {
			t.Fatal(readErr)
		}
		for _, line := range strings.Split(string(text), "\n") {
			if opts, ok := sessionOptions(line); ok {
				launches = append(launches, opts)
			}
		}
	}
	return launches
}

// sessionOptions is the options of a recorded `podman run` line that starts a ccy session.
func sessionOptions(line string) ([]string, bool) {
	fields := strings.Fields(line)
	run := slices.Index(fields, "run")
	if run < 0 || !strings.Contains(line, "--label ccy=true") {
		return nil, false
	}
	rest := fields[run+1:]
	end := slices.IndexFunc(rest, func(f string) bool { return strings.HasPrefix(f, "claude-yolo") })
	if end < 0 {
		return nil, false
	}
	opts := make([]string, end)
	for i, f := range rest[:end] {
		// The recording quotes an argument that holds a shell character, and writes the test
		// directory, an absolute path, as {sandbox}.
		opts[i] = strings.ReplaceAll(strings.Trim(f, "'"), "{sandbox}", "/sandbox")
	}
	return opts, true
}

// The allowlist is written from what the launcher emits, so a launcher change that adds an option
// to every session would make every liaison launch fail to start. This holds the two together.
func TestEveryRecordedSessionLaunchStartsAsALiaison(t *testing.T) {
	launches := recordedSessionLaunches(t)
	if len(launches) < 10 {
		t.Fatalf("only %d recorded session launches were found: the recordings or this reader changed", len(launches))
	}
	refused := map[string]bool{}
	for _, opts := range launches {
		if _, err := seatwall.Apply(append([]string{"--label", seatwall.Label}, opts...)); err != nil {
			refused[err.Error()] = true
		}
	}
	for why := range refused {
		t.Errorf("a recorded session launch is refused as a liaison launch: %s", why)
	}
}

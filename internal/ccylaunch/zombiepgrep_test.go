package ccylaunch

import (
	"path/filepath"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// statusPgrep exits with STUB_PGREP: 0 found, 1 none, anything else could not look.
const statusPgrep = `#!/usr/bin/env bash
exit "${STUB_PGREP:-1}"
`

func newPgrepWorld(t *testing.T) *dockerMenuWorld {
	t.Helper()

	w := newDockerMenuWorld(t)
	if err := rootfs.WriteFile(filepath.Join(w.root, "bin", "pgrep"), []byte(statusPgrep), 0o755); err != nil {
		t.Fatal(err)
	}

	return w
}

// A pgrep that could not look once read as "no run process", and the container was offered for
// stopping as a zombie (issue 250).
func TestTheZombieScanOnlyTakesPgrepsOwnNoForAZombie(t *testing.T) {
	cases := map[string]struct {
		pgrep  string
		fails  bool
		output map[string]int
	}{
		"a run process found":  {"0", false, map[string]int{"(?m)^proj_yolo$": 0}},
		"no run process":       {"1", false, map[string]int{"(?m)^proj_yolo$": 1}},
		"pgrep could not look": {"3", true, map[string]int{"(?m)^proj_yolo$": 0, "pgrep could not look": 1}},
		"pgrep is not there":   {"127", true, map[string]int{"(?m)^proj_yolo$": 0, "pgrep could not look": 1}},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := newPgrepWorld(t).run(t, "find_zombie_containers yolo", "", "STUB_PGREP="+c.pgrep)
			if (got.rc != 0) != c.fails {
				t.Errorf("exit %d; output:\n%s", got.rc, got.out)
			}

			expectLines(t, got.out, c.output)
		})
	}
}

// The table of --top says what it knows of each row: an orphan only on pgrep's own no.
func TestTheTopTableOnlyTakesPgrepsOwnNoForAnOrphan(t *testing.T) {
	for pgrep, want := range map[string]string{"0": "active", "1": `orphan\?`, "3": "unknown"} {
		got := newPgrepWorld(t).run(t, menuStubs+"show_container_top yolo", "q\n", "STUB_PGREP="+pgrep)

		expectLines(t, got.out, map[string]int{"proj_yolo .* " + want: 1})
	}
}

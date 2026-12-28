package bashlimits_test

import (
	"os"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/bashlimits"
)

// Scratch measurer, never committed: MEASURE_FILES names the files, one per line.
func TestScratchMeasure(t *testing.T) {
	list := os.Getenv("MEASURE_FILES")
	if list == "" {
		t.Skip("MEASURE_FILES not set")
	}

	for _, path := range strings.Split(strings.TrimSpace(list), "\n") {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		m, err := bashlimits.Measure(src)
		if err != nil {
			t.Logf("MEASURE-ERR %s: %v", path, err)

			continue
		}

		fits := m.Code <= 60 && m.Stmts <= 90 && m.Funcs <= 4 && !m.Assoc && !m.UI && !m.Data
		t.Logf("MEASURE fits=%v code=%d stmts=%d funcs=%d assoc=%v ui=%v data=%v %s", fits, m.Code, m.Stmts, m.Funcs, m.Assoc, m.UI, m.Data, path)
	}
}

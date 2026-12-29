package ccylaunch

import (
	"path/filepath"
	"strings"
	"testing"
)

// An engine that cannot answer for an image once read as an engine with no such image, and the
// launch built over it (issue 250).
func TestImageBuildAnEngineThatCannotAnswerNeitherBuildsNorCarriesOn(t *testing.T) {
	t.Parallel()

	cases := map[string][]string{
		"the base image at a launch":    {"base.bash"},
		"a rebuild of Claude Code":      {"base.bash", "missing-for-claude"},
		"the project image at a launch": {"project.bash"},
	}
	for name, run := range cases {
		t.Run(name, func(t *testing.T) {
			w := builtWorld(t)
			w.writeFile(filepath.Join(w.state, "inspect-fails"), "")

			l := w.launch(run[0], nil, run[1:]...)

			if l.code == 0 {
				t.Errorf("the launch carried on: %s", l.stderr())
			}
			if built := w.builds(); len(built) != 0 {
				t.Errorf("built on an engine that could not answer: %q", built)
			}
			if !strings.Contains(l.stdout()+l.stderr(), "the storage is locked") {
				t.Errorf("the engine's words are not shown: %s", l.stderr())
			}
		})
	}
}

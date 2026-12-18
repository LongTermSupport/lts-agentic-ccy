package screen

import "testing"

// lts-agentic-ccy#224: a pane whose launcher is building the project image has no Claude
// Code drawn yet, and its last line is the build's own output.
func TestAPaneInTheMiddleOfAnImageBuildIsRecognised(t *testing.T) {
	cases := map[string]string{
		"announced":        "Project Dockerfile changed, rebuilding image...\n",
		"first time":       "Building project-specific image (first time)...\n",
		"base updated":     "Rebuilding to include: a change\n━━━━━━━━━━━━━━━━━━━━\n\n",
		"claude refresh":   "Updating Claude Code and rebuilding project image...\n",
		"a build step":     "Project Dockerfile changed, rebuilding image...\nSTEP 3/12: RUN dnf install -y thing\n",
		"a step's output":  "STEP 3/12: RUN dnf install -y thing\n--> Using cache 0a1b2c\n",
		"trailing blanks":  "STEP 3/12: RUN dnf install -y thing\n\n\n",
		"escape sequences": "\x1b[1mSTEP 3/12:\x1b[0m RUN dnf install -y thing\n",
	}
	for name, pane := range cases {
		if !AtImageBuild(pane) {
			t.Errorf("%s: %q is a build in progress", name, pane)
		}
	}
}

// A build that has finished and a launch that goes on from it is not a build in progress: its
// last line is the launcher's next output, so a launch that hangs after a build is not waited
// on for ever.
func TestAPaneThatHasMovedOnFromAnImageBuildIsNotOne(t *testing.T) {
	cases := map[string]string{
		"nothing drawn": "",
		"moved on":      "STEP 12/12: COMMIT\nSuccessfully tagged localhost/project:latest\nStarting container...\n",
		"claude drawn":  "STEP 12/12: COMMIT\n  Claude Code\n" + rule + "\n❯ \n" + rule + "\n",
		"a prompt":      "Project Dockerfile changed, rebuilding image...\nEnter passphrase for key 'k':\n",
	}
	for name, pane := range cases {
		if AtImageBuild(pane) {
			t.Errorf("%s: %q is not a build in progress", name, pane)
		}
	}
}

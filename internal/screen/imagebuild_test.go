package screen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// lts-agentic-ccy#224: a pane whose launcher is building the project image has no Claude
// Code drawn yet; a build's start is on it and nothing has ended it.
func TestAPaneInTheMiddleOfAnImageBuildIsRecognised(t *testing.T) {
	cases := map[string]string{
		"announced":                      "Project Dockerfile changed, rebuilding image...\n",
		"first time":                     "Building project-specific image (first time)...\n",
		"base updated":                   "Rebuilding to include: a change\n━━━━━━━━━━━━━━━━━━━━\n\n",
		"claude refresh":                 "Updating Claude Code and rebuilding project image...\n",
		"fast refresh":                   "Updating Claude Code in project image (fast)...\n",
		"forced":                         "Force rebuild requested...\n",
		"header only":                    "Building with Docker BuildKit for optimal caching...\nTip: apt/npm packages are cached between builds for speed\n\n",
		"a build step":                   "Project Dockerfile changed, rebuilding image...\nSTEP 3/12: RUN dnf install -y thing\n",
		"a step's output":                "STEP 3/12: RUN dnf install -y thing\n--> Using cache 0a1b2c\n",
		"a package manager's own output": "STEP 3/12: RUN dnf install -y thing\nInstalling: foo-1.2\nInstalling: bar-3.4\n\n",
		"trailing blanks":                "STEP 3/12: RUN dnf install -y thing\n\n\n",
		"escape sequences":               "\x1b[1mSTEP 3/12:\x1b[0m RUN dnf install -y thing\n",
		"queued behind another":          "ccy: waiting for process 4242 to finish building project-image (started 1m02s ago). A build can take many minutes.\n",
		"queued, no record yet":          "ccy: waiting for another build of project-image to finish (it has not written its record yet).\n",
	}
	for name, pane := range cases {
		if !AtImageBuild(pane) {
			t.Errorf("%s: %q is a build in progress", name, pane)
		}
	}
}

// The file holds the line the launcher prints before each image build and every line of its wait
// report; qa/buildwording holds the file to the launcher's sources.
func TestEveryLineTheLauncherAnnouncesABuildWithIsRecognised(t *testing.T) {
	content, err := os.ReadFile(filepath.Join("testdata", "build-announcements.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.SplitSeq(strings.TrimSpace(string(content)), "\n") {
		if !AtImageBuild(line + "\n") {
			t.Errorf("%q is not recognised as a build", line)
		}
	}
}

// A build that has finished or failed, a launch that goes on from it, a prompt a person must
// answer, and Claude Code drawn are not a build in progress: a launch that hangs after a build is
// not waited on for ever.
func TestAPaneThatHasMovedOnFromAnImageBuildIsNotOne(t *testing.T) {
	cases := map[string]string{
		"nothing drawn":                        "",
		"finished":                             "STEP 12/12: COMMIT\n--> abc123\nSuccessfully tagged localhost/project:latest\nabc123def456\n",
		"moved on":                             "STEP 12/12: COMMIT\nSuccessfully tagged localhost/project:latest\nStarting container...\n",
		"failed":                               "STEP 5/12: RUN false\nError: building at STEP \"RUN false\": exit status 1\n",
		"claude drawn":                         "STEP 12/12: COMMIT\n  Claude Code\n" + rule + "\n❯ \n" + rule + "\n",
		"a prompt":                             "Project Dockerfile changed, rebuilding image...\nEnter passphrase for key 'k':\n",
		"a second build after the first ended": "Successfully tagged a\nStarting container...\n",
	}
	for name, pane := range cases {
		if AtImageBuild(pane) {
			t.Errorf("%s: %q is not a build in progress", name, pane)
		}
	}
}

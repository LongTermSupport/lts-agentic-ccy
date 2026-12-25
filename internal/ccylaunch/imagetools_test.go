package ccylaunch

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// imageTool is a program the seats' own work relies on, so the image installs it by name and the
// build fails when it is not there. A tool that is present only because another package pulls it in
// leaves with that package (issue 215: xz and gitleaks, gone when the base image changed).
type imageTool struct {
	command string
	// installed is the text that proves the image installs it by name: an apt package line, or a
	// release download. Both it and the proof the bytes are the right ones sit in one RUN.
	installed *regexp.Regexp
	// verified is the text the same RUN must also hold: a check of the download against a published
	// sha256, or nothing more for a package, whose signature apt has already checked.
	verified *regexp.Regexp
}

var imageTools = []imageTool{
	{"xz", regexp.MustCompile(`(?m)\sxz-utils(?:\s|$)`), regexp.MustCompile(``)},
	{"gitleaks", regexp.MustCompile(`github\.com/gitleaks/gitleaks/releases/download/`), regexp.MustCompile(`sha256sum -c`)},
}

// runInstructions are the RUN instructions of a Dockerfile, each with its continuation lines
// joined, so the proof that a tool is installed and checked is read from one instruction.
func runInstructions(dockerfile string) []string {
	var runs []string

	joined := strings.ReplaceAll(dockerfile, "\\\n", " ")
	for _, line := range strings.Split(joined, "\n") {
		if strings.HasPrefix(line, "RUN ") {
			runs = append(runs, line)
		}
	}

	return runs
}

// installingRun is the RUN instruction that installs tool, or "" when none does.
func installingRun(runs []string, tool imageTool) string {
	for _, run := range runs {
		if tool.installed.MatchString(run) {
			return run
		}
	}

	return ""
}

func TestTheImageInstallsTheToolsTheSeatsRelyOnAndChecksTheyAreThere(t *testing.T) {
	t.Parallel()

	final := finalStage(t, fileText(t, filepath.Join(launcherDir(t), "Dockerfile")))
	runs := runInstructions(final)

	for _, tool := range imageTools {
		run := installingRun(runs, tool)
		if run == "" {
			t.Errorf("the image's last stage does not install %s by name", tool.command)

			continue
		}

		if !tool.verified.MatchString(run) {
			t.Errorf("the RUN that installs %s does not verify what it installed", tool.command)
		}

		if !strings.Contains(run, "&& command -v "+tool.command) {
			t.Errorf("the RUN that installs %s does not check `command -v %s` at build time", tool.command, tool.command)
		}
	}
}

// A check in some other RUN, or a hash check that belongs to another tool, does not stand for the
// tool's own: each proof is read from the one instruction that installs it.
func TestAnImageToolIsProvedByItsOwnInstallAndNotByAnotherRun(t *testing.T) {
	t.Parallel()

	const elsewhere = "FROM base\n" +
		"RUN apt-get install -y \\\n    xz-utils \\\n    curl\n" +
		"RUN curl https://github.com/other/other/releases/download/v1/o.tgz \\\n    && sha256sum -c - \\\n    && command -v xz\n" +
		"RUN curl https://github.com/gitleaks/gitleaks/releases/download/v1/g.tgz\n"

	runs := runInstructions(elsewhere)

	xz := installingRun(runs, imageTools[0])
	if xz == "" || strings.Contains(xz, "command -v xz") {
		t.Errorf("xz's install %q reads as holding a check that is in another RUN", xz)
	}

	gitleaks := installingRun(runs, imageTools[1])
	if gitleaks == "" || imageTools[1].verified.MatchString(gitleaks) || strings.Contains(gitleaks, "command -v gitleaks") {
		t.Errorf("gitleaks's install %q reads as verified and checked by another RUN's lines", gitleaks)
	}

	if installingRun(runInstructions("FROM base\nRUN apt-get install -y curl\n"), imageTools[0]) != "" {
		t.Error("a RUN that does not name xz-utils reads as installing it")
	}
}

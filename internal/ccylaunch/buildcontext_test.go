package ccylaunch

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fedora-desktop's tasks/claude-yolo-image.yml lays the build context down one file at a time,
// so a COPY of anything it does not lay down fails every host's image build, after the new
// launcher that needs the image is already installed. Add a source here only once that play
// lays it down. Every source it lays down is a file of this tree's launcher directory.
var laidDownByTheInstall = []string{
	"agent-browser-mode-required", "agent-browser-session-guard", "ccy-startup-info.txt",
	"docs/CCY-GUIDE.txt", "docs/CUSTOM-DOCKERFILES.txt", "entrypoint.sh", "fzf-pin.yml",
	"managed-settings.json", "optional/", "plugins/phpantom-lsp/", "skills/browsing/",
	"supervisor-plugins/",
}

func TestTheImageCopiesOnlyWhatTheInstallLaysInTheBuildContext(t *testing.T) {
	t.Parallel()

	copies := 0
	for _, line := range strings.Split(fileText(t, filepath.Join(launcherDir(t), "Dockerfile")), "\n") {
		words := strings.Fields(line)
		if len(words) == 0 || (words[0] != "COPY" && words[0] != "ADD") || strings.Contains(line, " --from=") {
			continue
		}
		for _, source := range words[1 : len(words)-1] {
			if strings.HasPrefix(source, "--") {
				continue
			}
			copies++
			if !slices.Contains(laidDownByTheInstall, source) {
				t.Errorf("%s: the install's play does not lay %s in the build context", line, source)
			}
		}
	}
	if copies == 0 {
		t.Fatal("no COPY from the build context was found")
	}
}

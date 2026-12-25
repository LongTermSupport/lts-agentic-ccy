package ccylaunch

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
)

// A command only programs call is installed under a _ccy- name, from the release's binary of the
// same name without the underscore (a cmd/ directory cannot start with one: the go tool skips
// it). The launcher, its libs, the entrypoint and the Dockerfile name those commands, so a name
// they use that no cmd/ directory builds is a command a host never gets.
var machineCommand = regexp.MustCompile(`\b_ccy-([a-z][a-z-]*[a-z])\b`)

func TestEveryMachineCommandTheLauncherFilesNameIsBuiltByTheRelease(t *testing.T) {
	t.Parallel()

	root := modroot.Dir(t)
	found := 0

	err := filepath.WalkDir(launcherDir(t), func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if entry.IsDir() {
			return nil
		}

		for _, match := range machineCommand.FindAllStringSubmatch(fileText(t, path), -1) {
			found++

			dir := filepath.Join(root, "cmd", "ccy-"+match[1])
			if info, statErr := os.Stat(dir); statErr != nil || !info.IsDir() {
				t.Errorf("%s names _ccy-%s, but no cmd/ccy-%s builds it for the release", path, match[1], match[1])
			}
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	if found == 0 {
		t.Fatal("no _ccy- command named in the launcher files: the scan is looking in the wrong place")
	}
}

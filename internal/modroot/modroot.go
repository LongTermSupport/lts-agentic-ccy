// Package modroot is how a test finds this repository's checkout: the directory of the go.mod
// that declares Module, found by walking up from where the test runs. A hand-counted climb of
// ".." elements breaks silently whenever a package moves (project_checkout_root_climb names the
// class); the module's own go.mod moves with the code.
package modroot

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// Module is this repository's module path, the one go.mod line that marks its root.
const Module = "github.com/LongTermSupport/lts-agentic-ccy"

// Find is the nearest directory at or above dir (absolute) whose go.mod declares Module.
func Find(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("modroot: start %q is not absolute", dir)
	}
	for at := filepath.Clean(dir); ; at = filepath.Dir(at) {
		path, err := modulePath(filepath.Join(at, "go.mod"))
		if err != nil {
			return "", err
		}
		if path == Module {
			return at, nil
		}
		if filepath.Dir(at) == at {
			return "", fmt.Errorf("modroot: no go.mod declaring %s at or above %s", Module, dir)
		}
	}
}

// Dir is the module root above the working directory; the test fails when there is none.
func Dir(tb testing.TB) string {
	tb.Helper()
	return dirFrom(tb, os.Getwd)
}

func dirFrom(tb testing.TB, getwd func() (string, error)) string {
	tb.Helper()
	wd, err := getwd()
	if err != nil {
		tb.Fatalf("modroot: %v", err)
		return ""
	}
	root, err := Find(wd)
	if err != nil {
		tb.Fatalf("%v", err)
		return ""
	}
	return root
}

// modulePath is the module path a go.mod declares, or "" when there is no file.
func modulePath(goMod string) (string, error) {
	data, err := rootfs.ReadFile(goMod)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("modroot: %w", err)
	}
	lines := bufio.NewScanner(bytes.NewReader(data))
	for lines.Scan() {
		rest, found := strings.CutPrefix(strings.TrimSpace(lines.Text()), "module ")
		if !found {
			continue
		}
		if comment := strings.Index(rest, "//"); comment >= 0 {
			rest = rest[:comment]
		}
		path := strings.TrimSpace(rest)
		if unquoted, unquoteErr := strconv.Unquote(path); unquoteErr == nil {
			path = unquoted
		}
		return path, nil
	}
	return "", nil
}

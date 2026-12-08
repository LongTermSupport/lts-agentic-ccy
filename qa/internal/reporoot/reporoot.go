// Package reporoot is how a QA module test finds the repository's checkout: the directory of the
// go.mod that declares the repository's root module, found by walking up from where the test
// runs, past the QA module's own go.mod. It is the QA module's twin of the root module's
// internal/modroot, which this module cannot import. A hand-counted climb of ".." elements breaks
// silently whenever a package moves (project_checkout_root_climb names the class).
package reporoot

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
)

// Module is the repository's root module path, the one go.mod line that marks the checkout root.
const Module = "github.com/LongTermSupport/lts-agentic-ccy"

// Find is the nearest directory at or above dir (absolute) whose go.mod declares Module.
func Find(dir string) (string, error) {
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("reporoot: start %q is not absolute", dir)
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
			return "", fmt.Errorf("reporoot: no go.mod declaring %s at or above %s", Module, dir)
		}
	}
}

// Dir is the repository root above the working directory; the test fails when there is none.
func Dir(t testing.TB) string {
	t.Helper()
	return dirFrom(t, os.Getwd)
}

func dirFrom(t testing.TB, getwd func() (string, error)) string {
	t.Helper()
	wd, err := getwd()
	if err != nil {
		t.Fatalf("reporoot: %v", err)
		return ""
	}
	root, err := Find(wd)
	if err != nil {
		t.Fatalf("%v", err)
		return ""
	}
	return root
}

// modulePath is the module path a go.mod declares, or "" when there is no file.
func modulePath(goMod string) (string, error) {
	data, err := os.ReadFile(goMod)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("reporoot: %w", err)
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

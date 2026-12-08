package discovery

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/proc"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/qatrees"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

// These tests run the real git and the repository's own trees table over a real work tree: what
// the fake git of the other tests cannot show.

// repoTrees is the repository's own trees table.
func repoTrees(t *testing.T) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(reporoot.Dir(t), qatrees.File))
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// gitTree makes a real git work tree holding the repository's trees table: tracked files, an
// ignored one, an untracked one.
func gitTree(t *testing.T) string {
	t.Helper()
	trees := repoTrees(t)
	root := t.TempDir()
	git := func(args ...string) {
		t.Helper()
		res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: append([]string{"git"}, args...), Dir: root})
		if err != nil || res.Code != 0 {
			t.Fatalf("git %v: %v %+v", args, err, res)
		}
	}
	git("init", "-q")
	for rel, text := range map[string]string{
		"a.bash":                   "echo a\n",
		"tool":                     "#!/usr/bin/env bash\n",
		"py/b.py":                  "print(1)\n",
		"playbooks/p.yml":          "- hosts: all\n",
		"tests/helpers/test_h.py":  "x = 1\n",
		"files/t.j2":               "#!/usr/bin/env python3\n{{ x }}\n",
		".gitignore":               "ignored.bash\n",
		"untracked/vendored.bash":  "echo no\n",
		"README.md":                "text\n",
		"scripts/not-a-gate.bash2": "x\n",
		qatrees.File:               trees,
	} {
		path := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("add", ".")
	if err := os.WriteFile(filepath.Join(root, "ignored.bash"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

// listOver runs the command over a root and returns the exit code, the paths and stderr.
func listOver(t *testing.T, root, list string) (ExitCode, []string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Main([]string{"--root", root, list}, Env{Stdout: &out, Stderr: &errOut, Cwd: root, Runner: proc.OS{}})
	var paths []string
	for p := range strings.SplitSeq(out.String(), "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return code, paths, errOut.String()
}

// D14
func TestTheCommandListsARealTree(t *testing.T) {
	root := gitTree(t)
	for list, want := range map[string]string{
		"shell":                root + "/a.bash\n" + root + "/tool",
		"python":               root + "/py/b.py\n" + root + "/tests/helpers/test_h.py",
		"python-templates":     root + "/files/t.j2",
		"tracked-shell":        "a.bash\ntool",
		"tracked-python":       "py/b.py\ntests/helpers/test_h.py",
		"tracked-playbooks":    "playbooks/p.yml",
		"tracked-helper-tests": "tests/helpers/test_h.py",
	} {
		t.Run(list, func(t *testing.T) {
			code, paths, stderr := listOver(t, root, list)
			if got := strings.Join(paths, "\n"); code != ExitOK || got != want {
				t.Fatalf("exit %d\nstdout %q\nstderr %s\nwant %q", code, got, stderr, want)
			}
		})
	}
}

func TestTheCommandKeepsSpacesAndLeavesAnEmptyListEmpty(t *testing.T) {
	root := gitTree(t)
	if err := os.WriteFile(filepath.Join(root, "sp ace.bash"), []byte("x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, paths, stderr := listOver(t, root, "shell")
	if code != ExitOK || !slices.Contains(paths, root+"/sp ace.bash") {
		t.Fatalf("exit %d %q %s", code, paths, stderr)
	}
	if err := os.Remove(filepath.Join(root, "files/t.j2")); err != nil {
		t.Fatal(err)
	}
	code, paths, stderr = listOver(t, root, "python-templates")
	if code != ExitOK || len(paths) != 0 {
		t.Fatalf("exit %d %q %s", code, paths, stderr)
	}
}

func TestTheCommandCannotRunWhenTheListCannotBeMade(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, filepath.Dir(qatrees.File)), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, qatrees.File), []byte(repoTrees(t)), 0o600); err != nil {
		t.Fatal(err)
	}
	code, paths, stderr := listOver(t, root, "shell")
	if code != ExitCannotRun || len(paths) != 0 || !strings.Contains(stderr, "ERROR: cannot list the files git would publish") {
		t.Fatalf("exit %d %q %s", code, paths, stderr)
	}
}

// D4, D9: on this repository, the lists agree with git and with each other.
func TestTheRealTreeListsAgreeWithGit(t *testing.T) {
	root := reporoot.Dir(t)
	run := func(list string) []string {
		t.Helper()
		var out, errOut bytes.Buffer
		code := Main([]string{list}, Env{Stdout: &out, Stderr: &errOut, Cwd: root, Runner: proc.OS{}})
		if code != ExitOK {
			t.Fatalf("%s: exit %d: %s", list, code, errOut.String())
		}
		var paths []string
		for p := range strings.SplitSeq(out.String(), "\x00") {
			if p != "" {
				paths = append(paths, strings.TrimPrefix(p, root+"/"))
			}
		}
		return paths
	}
	for _, pair := range [][2]string{{"shell", "tracked-shell"}, {"python", "tracked-python"}} {
		found, tracked := run(pair[0]), run(pair[1])
		for _, rel := range tracked {
			if !slices.Contains(found, rel) {
				t.Errorf("%s misses the tracked file %s", pair[0], rel)
			}
		}
	}
	for _, list := range []string{"tracked-playbooks", "tracked-helper-tests"} {
		if len(run(list)) == 0 {
			t.Errorf("%s is empty on this repository", list)
		}
	}
}

// D15: git prints an untracked nested repository as one entry, "nested/", and lists none of its
// files; the run stops naming it rather than dropping the files from every gate.
func TestAnUntrackedNestedRepositoryStopsTheRunNamingIt(t *testing.T) {
	root := gitTree(t)
	nested := filepath.Join(root, "nested")
	if err := os.MkdirAll(nested, 0o750); err != nil {
		t.Fatal(err)
	}
	res, err := proc.OS{}.Run(context.Background(), proc.Cmd{Argv: []string{"git", "init", "-q"}, Dir: nested})
	if err != nil || res.Code != 0 {
		t.Fatalf("git init: %v %+v", err, res)
	}
	for name, text := range map[string]string{"inner-tool": "#!/bin/bash\n", "inner.bash": "x\n"} {
		if err := os.WriteFile(filepath.Join(nested, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, list := range []string{"shell", "python", "python-templates"} {
		t.Run(list, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := Main([]string{"--root", root, list}, Env{Stdout: &out, Stderr: &errOut, Cwd: root, Runner: proc.OS{}})
			if code != ExitCannotRun || out.Len() != 0 || !strings.Contains(errOut.String(), "ERROR:") || !strings.Contains(errOut.String(), "nested/") {
				t.Fatalf("exit %d\nstdout %q\nstderr %s", code, out.String(), errOut.String())
			}
		})
	}
}

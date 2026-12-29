// Command qa-lxc-attach-streams is the gate for the rule lxc-attach-file-stream: no command that
// reaches lxc-attach may have a standard stream on a file. It is a QA tool, not deployed
// anywhere; scripts/qa-lxc-attach-streams.bash builds and runs it.
package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/cmdmain"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/qatrees"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/lxcattach"
	kitmain "github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmain"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/discovery"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

func main() {
	if code, answered := cmdmain.AnswersVersion(os.Args[1:], os.Stdout, os.Stderr, int(lxcattach.ExitCannotRun)); answered {
		os.Exit(code)
	}
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if kitmain.RefuseClosedStdout() {
		return int(lxcattach.ExitCannotRun)
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: working directory: %v\n", err)
		return int(lxcattach.ExitCannotRun)
	}
	return int(lxcattach.Main(args, newEnv(os.Stdout, os.Stderr, cwd)))
}

// newEnv is the command's view of the machine: the real file system and the shared discovery's
// tracked shell scripts.
func newEnv(stdout, stderr io.Writer, cwd string) lxcattach.Env {
	return lxcattach.Env{
		Stdout:  stdout,
		Stderr:  stderr,
		Cwd:     cwd,
		Resolve: filepath.EvalSymlinks,
		Open:    os.DirFS,
		Tracked: tracked,
	}
}

// underRoot is the absolute path file as the slash path the discovery takes, relative to root
// (which lxcattach.Main has already made free of symlinks, through Env.Resolve). A file outside
// the root is refused.
func underRoot(root, file string) (string, error) {
	dir, err := filepath.EvalSymlinks(filepath.Dir(file))
	if err != nil {
		return "", fmt.Errorf("cannot read the excluded trees %s: %w", file, err)
	}
	rel, err := filepath.Rel(root, filepath.Join(dir, filepath.Base(file)))
	if err != nil || !filepath.IsLocal(rel) {
		return "", fmt.Errorf("the excluded trees %s is outside the root %s", file, root)
	}
	return filepath.ToSlash(rel), nil
}

// tracked is the shared discovery's tracked-shell list (git's index, less deleted files and the
// excluded trees), repository-relative. The discovery bounds its own git processes.
func tracked(root, trees string) ([]string, error) {
	var stdout, stderr bytes.Buffer
	denv := discovery.Env{Stdout: &stdout, Stderr: &stderr, Cwd: root, Runner: proc.OS{}, TreesFile: qatrees.File}
	if trees != "" {
		rel, err := underRoot(root, trees)
		if err != nil {
			return nil, err
		}
		denv.TreesFile = rel
	}
	if code := discovery.Main([]string{"--root", root, "tracked-shell"}, denv); code != discovery.ExitOK {
		return nil, fmt.Errorf("discovery of the tracked shell scripts failed: %s", strings.TrimSpace(strings.TrimPrefix(stderr.String(), "ERROR: ")))
	}
	var rels []string
	for rel := range strings.SplitSeq(stdout.String(), "\x00") {
		if rel != "" {
			rels = append(rels, rel)
		}
	}
	return rels, nil
}

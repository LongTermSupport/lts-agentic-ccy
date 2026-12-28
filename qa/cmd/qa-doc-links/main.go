// Command qa-doc-links is the QA gate for dead links in the repository's markdown (qa/doclinks,
// whose package doc is the rule). Each -skip "directory/=reason" exempts a directory. It is a QA
// tool, not deployed anywhere; the doc-links stage runs it from the qa directory.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/doclinks"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/cmdmain"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
	kitmain "github.com/LongTermSupport/lts-agentic-go-kit/qakit/cmdmain"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/gittree"
	"github.com/LongTermSupport/lts-agentic-go-kit/qakit/proc"
)

// gitTimeout bounds the git listing.
const gitTimeout = 2 * time.Minute

func main() {
	code, answered := cmdmain.AnswersVersion(os.Args[1:], os.Stdout, os.Stderr, doclinks.ExitCannotRun)
	if answered {
		os.Exit(code)
	}
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if kitmain.RefuseClosedStdout() {
		return doclinks.ExitCannotRun
	}
	var skips []doclinks.Skip
	flags := flag.NewFlagSet("qa-doc-links", flag.ContinueOnError)
	flags.Func("skip", `exempt a directory, as "directory/=reason"`, func(arg string) error {
		skip, err := doclinks.ParseSkip(arg)
		if err != nil {
			return err
		}
		skips = append(skips, skip)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return doclinks.ExitCannotRun
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "✗ doc-links: unexpected argument %q\n", flags.Arg(0))
		return doclinks.ExitCannotRun
	}

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ doc-links: working directory: %v\n", err)
		return doclinks.ExitCannotRun
	}
	root, err := reporoot.Find(cwd)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ doc-links: %v\n", err)
		return doclinks.ExitCannotRun
	}
	files, err := tracked(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ doc-links: %v\n", err)
		return doclinks.ExitCannotRun
	}
	return doclinks.Run(os.DirFS(root), files, skips, os.Stdout, os.Stderr)
}

// tracked lists the files git tracks in root.
func tracked(root string) ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	tree, err := gittree.Open(ctx, proc.OS{}, filepath.EvalSymlinks, root)
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	res, err := proc.OS{}.Run(ctx, tree.Cmd("ls-files", "-z", "--cached", "--others"))
	if err != nil {
		return nil, fmt.Errorf("git ls-files: %w", err)
	}
	if err := res.CutShort(); err != nil {
		return nil, fmt.Errorf("git ls-files %w", err)
	}
	if res.Code != 0 {
		return nil, fmt.Errorf("git ls-files exited %d: %s", res.Code, strings.TrimSpace(res.Stderr))
	}
	var files []string
	for p := range strings.SplitSeq(res.Stdout, "\x00") {
		if p != "" {
			files = append(files, p)
		}
	}
	return files, nil
}

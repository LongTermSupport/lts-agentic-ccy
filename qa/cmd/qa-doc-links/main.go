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
	files, submodules, err := tracked(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "✗ doc-links: %v\n", err)
		return doclinks.ExitCannotRun
	}
	return doclinks.Run(os.DirFS(root), files, submodules, skips, os.Stdout, os.Stderr)
}

// submoduleMode is the index mode of a submodule's entry.
const submoduleMode = "160000 "

// tracked lists the entries git tracks in root, and those of them that are submodules.
func tracked(root string) (files, submodules []string, err error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitTimeout)
	defer cancel()
	tree, err := gittree.Open(ctx, proc.OS{}, filepath.EvalSymlinks, root)
	if err != nil {
		return nil, nil, fmt.Errorf("git ls-files: %w", err)
	}
	res, err := proc.OS{}.Run(ctx, tree.Cmd("ls-files", "-z", "--cached", "--stage"))
	if err != nil {
		return nil, nil, fmt.Errorf("git ls-files: %w", err)
	}
	if err := res.CutShort(); err != nil {
		return nil, nil, fmt.Errorf("git ls-files %w", err)
	}
	if res.Code != 0 {
		return nil, nil, fmt.Errorf("git ls-files exited %d: %s", res.Code, strings.TrimSpace(res.Stderr))
	}
	// Each entry is "mode object stage", a tab, and the path.
	for entry := range strings.SplitSeq(res.Stdout, "\x00") {
		if entry == "" {
			continue
		}
		stage, p, found := strings.Cut(entry, "\t")
		if !found {
			return nil, nil, fmt.Errorf("git ls-files: no path in entry %q", entry)
		}
		files = append(files, p)
		if strings.HasPrefix(stage, submoduleMode+"0") {
			submodules = append(submodules, p)
		}
	}
	return files, submodules, nil
}

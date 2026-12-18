package ccylaunch

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/checkoutpin"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// F25, the checkout files the bash launcher writes and binds that no person approves (Plan 00266
// review findings 1 and 6), which it reaches only through these questions and so only through an
// os.Root of the checkout (internal/checkoutpin C1-C3): a link a container put at one of them, or a
// .claude/ccy linked out of the checkout, is exit 1 naming the file, never followed.
//
//   - `--private-mounts CHECKOUT DIR [RELABEL]` copies each private file the checkout holds, the
//     .claude/ccy/ccy.env.local and the pinned private-terms list the git hooks read, into a new
//     private file of DIR (the launch's own temporary directory) and prints, a token a line, the
//     -v pair that binds each copy read-only over the workspace's own: the bytes judged are the
//     bytes bound, and a link swapped in after the check binds nothing. The copy is taken at launch,
//     so a list pinned later is seen from the next launch. No file is exit 0 and nothing.
//   - `--checkout-files CHECKOUT gitignore` writes .claude/ccy/.gitignore as F12's prelude does
//     (rewritten without its ignore-everything line, each missing exception added), its words on
//     stdout; `--checkout-files CHECKOUT dist` is the prelude's ccy.env.local.dist and its
//     ccy.env.local version check, its words on stderr. Each write replaces the file whole.
//
// CHECKOUT and DIR are absolute; anything else is exit 64. Answered under CCY_LEGACY too: the bash
// launcher asks them.
const (
	privateMountsFlag = "--private-mounts"
	checkoutFilesFlag = "--checkout-files"
	privateUsage      = "usage: claude-yolo " + privateMountsFlag + " CHECKOUT DIR [RELABEL]\n"
	filesUsage        = "usage: claude-yolo " + checkoutFilesFlag + " CHECKOUT gitignore|dist\n"

	// pinnedTermsRel is the private-terms list the install's IaC pins in the git common directory,
	// which a launched checkout holds at its root.
	pinnedTermsRel = ".git/private-terms-pinned"
)

// privateFile is a checkout file bound read-only at its workspace path; under, when set, is the
// directory it lives in, which a linked worktree or a submodule has as a file, so it has no such file.
type privateFile struct{ rel, target, under string }

var privateFiles = []privateFile{
	{localRel, "/workspace/" + localRel, ""},
	{pinnedTermsRel, "/workspace/" + pinnedTermsRel, ".git"},
}

// isRealDir is whether checkout/rel is a directory itself, not a link to one; a path that is not
// there is no directory, and one that cannot be looked at is an error naming it.
func isRealDir(checkout, rel string) (bool, error) {
	path := filepath.Join(checkout, rel)

	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("%s: %w", path, err)
	}

	return info.IsDir(), nil
}

// privateMounts is F25's copy.
func (f Front) privateMounts() term.ExitCode {
	if len(f.Args) < 3 || len(f.Args) > 4 || !filepath.IsAbs(f.Args[1]) || !filepath.IsAbs(f.Args[2]) {
		return f.usage(privateUsage)
	}
	checkout, err := checkoutpin.RealCheckout(f.Args[1])
	if err != nil {
		return f.fail("ccy: " + err.Error())
	}
	options := "ro"
	if len(f.Args) == 4 && f.Args[3] != "" {
		if f.Args[3] != "z" && f.Args[3] != "Z" {
			return f.usage(privateUsage)
		}
		options += "," + f.Args[3]
	}
	var out strings.Builder
	for _, file := range privateFiles {
		if file.under != "" {
			isDir, err := isRealDir(checkout, file.under)
			if err != nil {
				return f.fail("ccy: not binding this checkout's own files: " + err.Error())
			}

			if !isDir {
				continue
			}
		}
		copied, present, err := checkoutpin.CopyOut(checkout, file.rel, f.Args[2])
		if err != nil {
			return f.fail("ccy: not binding this checkout's own files: " + err.Error())
		}
		if present {
			out.WriteString("-v\n" + copied + ":" + file.target + ":" + options + "\n")
		}
	}
	var p term.Printer
	p.Print(f.Stdout, out.String())
	if err := p.Err(); err != nil {
		return f.fail("ccy: could not write the mounts: " + err.Error())
	}
	return term.ExitOK
}

// checkoutFiles is F25's writes.
func (f Front) checkoutFiles() term.ExitCode {
	if len(f.Args) != 3 || !filepath.IsAbs(f.Args[1]) || (f.Args[2] != "gitignore" && f.Args[2] != "dist") {
		return f.usage(filesUsage)
	}
	checkout, err := checkoutpin.RealCheckout(f.Args[1])
	if err != nil {
		return f.fail("ccy: " + err.Error())
	}
	f.Dir = checkout
	repo, why := f.readCheckoutFiles()
	if why != "" {
		return f.fail("ccy: " + why)
	}
	var p term.Printer
	if f.Args[2] == "gitignore" {
		err = repo.writeGitignore(&p)
	} else {
		err = repo.syncDist(&p)
	}
	if err != nil {
		return f.fail("ccy: " + err.Error())
	}
	if err := p.Err(); err != nil {
		return f.fail("ccy: could not write the answer: " + err.Error())
	}
	return term.ExitOK
}

package ccylaunch

import (
	"context"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/engine"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// F29, --image-exists ENGINE IMAGE: whether the engine has IMAGE, for the bash launcher, which
// cannot tell "no such image" from an engine that failed by an exit status (issue 250). Exit 0
// with "yes" or "no" on stdout; 1 the engine could not be asked, the cause on stderr. Answered
// under CCY_LEGACY too: the bash asks it.
const (
	imageExistsFlag  = "--image-exists"
	imageExistsUsage = "usage: claude-yolo " + imageExistsFlag + " ENGINE IMAGE\n"
)

// imageExists is F29.
func (f Front) imageExists(ctx context.Context) term.ExitCode {
	if len(f.Args) != 3 {
		return f.usage(imageExistsUsage)
	}
	image := f.Args[2]
	unasked := "ccy: the engine could not be asked for the image " + image + ": "
	eng, err := engine.New(engine.Kind(f.Args[1]), f.Runner)
	if err != nil {
		return f.fail(unasked + err.Error())
	}
	exists, err := eng.ImageExists(ctx, image)
	if err != nil {
		return f.fail(unasked + strings.TrimSpace(err.Error()))
	}
	answer := "no\n"
	if exists {
		answer = "yes\n"
	}
	var p term.Printer
	p.Print(f.Stdout, answer)
	if err := p.Err(); err != nil {
		return f.fail("ccy: could not write the answer: " + err.Error())
	}
	return term.ExitOK
}

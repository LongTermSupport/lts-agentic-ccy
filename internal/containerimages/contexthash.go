package containerimages

import (
	"fmt"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/imagecontext"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const verbContextHash = "context-hash"

// contextHash prints the hash of an image build context, and nothing else on stdout, because the
// launcher compares and passes it as it is.
func (a App) contextHash(dir string) term.ExitCode {
	hash, err := imagecontext.Hash(dir)
	if err != nil {
		if code := a.print(a.Env.Stderr, fmt.Sprintf("container-images: %v\n", err)); code != term.ExitOK {
			return code
		}

		return term.ExitFailure
	}

	return a.print(a.Env.Stdout, hash+"\n")
}

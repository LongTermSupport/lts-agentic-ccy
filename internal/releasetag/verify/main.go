// Command verify fails unless a release tag's signature verifies:
// verify <checkout> <tag> <commit> <branch>, the signers being those the branch holds.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/releasetag"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func main() {
	if err := run(context.Background(), execx.OS{}, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "::error::verify:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, runner execx.Runner, args []string) error {
	if len(args) != 4 {
		return errors.New("usage: verify <checkout> <tag> <commit> <branch>")
	}
	return releasetag.Verify(ctx, runner, args[0], args[1], args[2], args[3])
}

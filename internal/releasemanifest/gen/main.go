// Command gen prints ccy-manifest.json for the release of a tag: gen <checkout> <tag> <commit>.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/releasemanifest"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "gen:", err)
		os.Exit(1)
	}
}

func run(args []string, out io.Writer) error {
	if len(args) != 3 {
		return errors.New("usage: gen <checkout> <tag> <commit>")
	}
	m, err := releasemanifest.Build(args[0], args[1], args[2])
	if err != nil {
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	return enc.Encode(m)
}

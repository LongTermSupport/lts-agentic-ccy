// Command ccy-verify-release compares an install, or a kept copy, with a signed release: it
// verifies the signature of the release's sha256sums.txt and the manifest's digest, then compares
// each directory given with what the manifest installs there. It exits 0 only when nothing differs,
// 1 when something does and 2 when the release or the request cannot be compared with.
// See internal/releaseverify.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"unicode"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/releasemanifest"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/releaseverify"
	"github.com/LongTermSupport/lts-agentic-ccy/version"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const (
	usage = "usage: ccy-verify-release --sums FILE --signature FILE --signers FILE --manifest FILE " +
		"--arch amd64|arm64 --dir CLASS=DIRECTORY... (classes: user-bin, launcher-lib, cc-lib, image-context, gate)"
	exitDiffers    = 1
	exitUnverified = 2
	exitUsage      = 64
	exitWrite      = 74
)

func main() {
	if code, asked := version.Answer(os.Args[1:], os.Stdout, os.Stderr); asked {
		os.Exit(code)
	}

	os.Exit(run(context.Background(), execx.OS{}, os.Args[1:], os.Stdout, os.Stderr))
}

func request(args []string) (releaseverify.Request, error) {
	r := releaseverify.Request{Dirs: map[releasemanifest.Class]string{}}
	flags := flag.NewFlagSet("ccy-verify-release", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&r.Sums, "sums", "", "")
	flags.StringVar(&r.Signature, "signature", "", "")
	flags.StringVar(&r.Signers, "signers", "", "")
	flags.StringVar(&r.Manifest, "manifest", "", "")
	flags.StringVar(&r.Arch, "arch", "", "")
	flags.Func("dir", "", func(value string) error {
		class, dir, _ := strings.Cut(value, "=")
		if _, twice := r.Dirs[releasemanifest.Class(class)]; twice || class == "" || dir == "" {
			return fmt.Errorf("--dir %q: want one CLASS=DIRECTORY for each class", value)
		}

		r.Dirs[releasemanifest.Class(class)] = dir

		return nil
	})

	if err := flags.Parse(args); err != nil {
		return r, err
	}

	if flags.NArg() != 0 || r.Sums == "" || r.Signature == "" || r.Signers == "" || r.Manifest == "" || r.Arch == "" {
		return r, errors.New("a file, the architecture or a directory is missing, or a word is extra")
	}

	return r, nil
}

func run(ctx context.Context, runner execx.Runner, args []string, out, errOut io.Writer) int {
	r, err := request(args)
	if err != nil {
		return say(errOut, exitUsage, err.Error(), usage)
	}

	report, err := releaseverify.Verify(ctx, runner, r)
	if err != nil {
		return say(errOut, exitUnverified, err.Error())
	}

	if n := len(report.Differences); n != 0 {
		return say(errOut, exitDiffers, append(report.Differences, fmt.Sprintf("%d differences from ccy %s", n, report.Version))...)
	}

	return say(out, 0, fmt.Sprintf("%d files match ccy %s (contents compared, not file modes)", report.Checked, report.Version))
}

// say writes each line and returns the exit code; a line that cannot be written is exit 74, so a
// caller never reads a lost report as a pass. A line holding a control character, which a path
// can, is written quoted, so it stays one line.
func say(to io.Writer, code int, lines ...string) int {
	for _, line := range lines {
		if strings.ContainsFunc(line, unicode.IsControl) {
			line = strconv.Quote(line)
		}

		if _, err := fmt.Fprintln(to, "ccy-verify-release: "+line); err != nil {
			return exitWrite
		}
	}

	return code
}

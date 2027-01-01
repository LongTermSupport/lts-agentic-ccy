package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/releasemanifest"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func arguments() []string {
	return []string{
		"--sums", "s", "--signature", "g", "--signers", "k", "--manifest", "m", "--arch", "amd64",
		"--dir", "user-bin=/a", "--dir", "cc-lib=/b=c",
	}
}

func TestTheArgumentsAreTheRequest(t *testing.T) {
	r, err := request(arguments())
	if err != nil {
		t.Fatal(err)
	}

	if r.Sums != "s" || r.Signature != "g" || r.Signers != "k" || r.Manifest != "m" || r.Arch != "amd64" {
		t.Errorf("request %+v", r)
	}

	if len(r.Dirs) != 2 || r.Dirs[releasemanifest.UserBin] != "/a" || r.Dirs[releasemanifest.CCLib] != "/b=c" {
		t.Errorf("directories %v", r.Dirs)
	}
}

func TestAWrongCommandLineIsRefused(t *testing.T) {
	for name, args := range map[string][]string{
		"nothing":            {},
		"no signers":         {"--sums", "s", "--signature", "g", "--manifest", "m", "--arch", "amd64"},
		"an unknown flag":    append(arguments(), "--other", "x"),
		"a word":             append(arguments(), "x"),
		"a dir with no path": append(arguments(), "--dir", "gate="),
		"a class twice":      append(arguments(), "--dir", "user-bin=/d"),
	} {
		var out, errOut bytes.Buffer
		if code := run(t.Context(), &execx.Fake{}, args, &out, &errOut); code != exitUsage || !strings.Contains(errOut.String(), "usage:") {
			t.Errorf("%s: exit %d, stderr %q", name, code, errOut.String())
		}
	}
}

// A release that cannot be checked is a failure, never a pass.
func TestAFailureToVerifyExitsNonZero(t *testing.T) {
	var errOut bytes.Buffer
	if code := run(t.Context(), &execx.Fake{}, arguments(), io.Discard, &errOut); code != 1 || errOut.Len() == 0 {
		t.Errorf("exit %d, stderr %q", code, errOut.String())
	}
}

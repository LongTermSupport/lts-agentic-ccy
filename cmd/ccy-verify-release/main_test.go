package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/releasemanifest"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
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

// A release that cannot be checked is told apart from an install that differs.
func TestAFailureToVerifyExitsNonZero(t *testing.T) {
	var errOut bytes.Buffer
	if code := run(t.Context(), &execx.Fake{}, arguments(), io.Discard, &errOut); code != 2 || errOut.Len() == 0 {
		t.Errorf("exit %d, stderr %q", code, errOut.String())
	}
}

// A path in a system error cannot add a line to what is said.
func TestAPathCannotAddALineToAnError(t *testing.T) {
	args := arguments()
	args[1] = filepath.Join(t.TempDir(), "none\nccy-verify-release: 1 files match")

	var errOut bytes.Buffer
	if code := run(t.Context(), &execx.Fake{}, args, io.Discard, &errOut); code != exitUnverified ||
		strings.Count(errOut.String(), "\n") != 1 {
		t.Errorf("exit %d, stderr %q", code, errOut.String())
	}
}

// install writes a release of one file and an install holding installed in its place, and gives
// the command line that compares them. The signature is the runner's to answer.
func install(t *testing.T, installed string) ([]string, *execx.Fake) {
	t.Helper()
	dir := t.TempDir()
	digest := func(data []byte) string {
		sum := sha256.Sum256(data)

		return hex.EncodeToString(sum[:])
	}

	manifest, err := json.Marshal(releasemanifest.Manifest{
		Schema:   1,
		Version:  "9.9.9",
		Commands: []releasemanifest.Command{{Asset: "inside", Name: "inside", Class: releasemanifest.Image}},
		Files:    []releasemanifest.File{{SHA256: digest([]byte("cc")), Class: releasemanifest.CCLib, Name: "cc"}},
		Owned:    []releasemanifest.Dir{{Class: releasemanifest.LauncherLib, Name: "lib"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	for name, data := range map[string]string{
		"ccy-manifest.json": string(manifest),
		"sha256sums.txt":    digest(manifest) + "  ccy-manifest.json\n",
		"cc":                installed,
	} {
		if err := rootfs.WriteFile(filepath.Join(dir, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	signed := &execx.Fake{}
	signed.On([]string{"ssh-keygen"}, execx.Result{})

	return []string{
		"--sums", filepath.Join(dir, "sha256sums.txt"), "--signature", "g", "--signers", "k",
		"--manifest", filepath.Join(dir, "ccy-manifest.json"), "--arch", "amd64", "--dir", "cc-lib=" + dir,
	}, signed
}

func TestAFaithfulInstallExitsZero(t *testing.T) {
	args, signed := install(t, "cc")

	var out, errOut bytes.Buffer
	if code := run(t.Context(), signed, args, &out, &errOut); code != 0 || errOut.Len() != 0 ||
		!strings.Contains(out.String(), "1 files match ccy 9.9.9") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}

func TestAnAlteredInstallExitsOne(t *testing.T) {
	args, signed := install(t, "other")

	var out, errOut bytes.Buffer
	if code := run(t.Context(), signed, args, &out, &errOut); code != 1 || out.Len() != 0 ||
		!strings.Contains(errOut.String(), "differs") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}

type broken struct{}

func (broken) Write([]byte) (int, error) { return 0, io.ErrClosedPipe }

// A report that cannot be written is never a pass.
func TestAReportThatCannotBeWrittenFails(t *testing.T) {
	args, signed := install(t, "cc")

	if code := run(t.Context(), signed, args, broken{}, io.Discard); code != exitWrite {
		t.Errorf("exit %d, want %d", code, exitWrite)
	}
}

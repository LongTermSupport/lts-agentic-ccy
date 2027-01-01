package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/releasemanifest"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// asCommand makes this test binary run as the command, for a documented script to call by name.
const asCommand = "CCY_TEST_AS_VERIFY_RELEASE"

func TestMain(m *testing.M) {
	if os.Getenv(asCommand) != "" {
		main()
	}

	os.Exit(m.Run())
}

// documented is the script under the marker in docs/release-files.md.
func documented(t *testing.T, marker string) string {
	t.Helper()

	doc, err := rootfs.ReadFile(filepath.Join(modroot.Dir(t), "docs", "release-files.md"))
	if err != nil {
		t.Fatal(err)
	}

	block := regexp.MustCompile("(?s)<!-- tested: " + marker + " -->\n\n```bash\n(.*?)```").FindSubmatch(doc)
	if block == nil {
		t.Fatalf("no script marked %q", marker)
	}

	return string(block[1])
}

// built is a signed release of this checkout and an install of it, as the documented scripts find
// them: work holds ccy-release, and env names the rest.
type built struct {
	work string
	env  map[string]string
}

func put(t *testing.T, path string, data []byte) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := rootfs.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func command(t *testing.T, dir, name string, args ...string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), name, args...)
	cmd.Dir = dir

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v: %s", name, args, err, out)
	}
}

func digestOf(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}

func buildRelease(t *testing.T) built {
	t.Helper()

	root := modroot.Dir(t)
	work := t.TempDir()
	release := filepath.Join(work, "ccy-release")

	m, err := releasemanifest.Build(root, "v9.9.9", strings.Repeat("0", 40))
	if err != nil {
		t.Fatal(err)
	}

	dirs := map[releasemanifest.Class]string{
		releasemanifest.UserBin:      filepath.Join(work, "user-bin"),
		releasemanifest.LauncherLib:  filepath.Join(work, "launcher-lib"),
		releasemanifest.CCLib:        filepath.Join(work, "cc-lib"),
		releasemanifest.ImageContext: filepath.Join(work, "image-context"),
	}

	for _, f := range m.Files {
		dir, installed := dirs[f.Class]
		if !installed {
			continue
		}

		data, err := rootfs.ReadFile(filepath.Join(root, f.Path))
		if err != nil {
			t.Fatal(err)
		}

		put(t, filepath.Join(dir, f.Name), data)
	}

	var sums strings.Builder

	asset := func(name string, data []byte) {
		put(t, filepath.Join(release, name), data)
		fmt.Fprintf(&sums, "%s  %s\n", digestOf(data), name)
	}

	for _, c := range m.Commands {
		data := []byte("the command " + c.Asset)
		asset(c.Asset+"-linux-amd64", data)

		if dir, installed := dirs[c.Class]; installed {
			put(t, filepath.Join(dir, c.Name), data)
		}
	}

	manifest, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}

	asset("ccy-manifest.json", manifest)
	command(t, root, "tar", "-czf", filepath.Join(release, "ccy-9.9.9.tar.gz"), "files", "docs")

	tarball, err := rootfs.ReadFile(filepath.Join(release, "ccy-9.9.9.tar.gz"))
	if err != nil {
		t.Fatal(err)
	}

	fmt.Fprintf(&sums, "%s  ccy-9.9.9.tar.gz\n", digestOf(tarball))
	put(t, filepath.Join(release, "sha256sums.txt"), []byte(sums.String()))

	key := filepath.Join(work, "key")
	command(t, work, "ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key)
	command(t, release, "ssh-keygen", "-q", "-Y", "sign", "-f", key, "-n", "file", "sha256sums.txt")

	public, err := rootfs.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}

	signers := filepath.Join(work, "release-signers")
	put(t, signers, append([]byte("release "), public...))

	bin := filepath.Join(work, "bin")
	if err := os.MkdirAll(bin, 0o750); err != nil {
		t.Fatal(err)
	}

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(self, filepath.Join(bin, "ccy-verify-release")); err != nil {
		t.Fatal(err)
	}

	return built{work: work, env: map[string]string{
		"PATH": bin + string(os.PathListSeparator) + os.Getenv("PATH"), asCommand: "1",
		"SIGNERS": signers, "ARCH": "amd64", "FILE": "files/var/local/claude-code/cc", "version": "v9.9.9",
		"USER_BIN": dirs[releasemanifest.UserBin], "LAUNCHER_LIB": dirs[releasemanifest.LauncherLib],
		"CC_LIB": dirs[releasemanifest.CCLib], "IMAGE_CONTEXT": dirs[releasemanifest.ImageContext],
	}}
}

func (b built) run(t *testing.T, script string) (string, error) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "bash", "-euo", "pipefail", "-c", script)
	cmd.Dir = b.work
	cmd.Env = os.Environ()

	for name, value := range b.env {
		cmd.Env = append(cmd.Env, name+"="+value)
	}

	out, err := cmd.CombinedOutput()

	return string(out), err
}

// spoil changes one asset of a downloaded release.
func (b built) spoil(t *testing.T, asset string) {
	t.Helper()

	path := filepath.Join(b.work, "ccy-release", asset)

	data, err := rootfs.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	put(t, path, append(data, '\n'))
}

// another puts a second tarball, holding its own FILE, beside the release's.
func (b built) another(t *testing.T) {
	t.Helper()

	other := t.TempDir()
	put(t, filepath.Join(other, b.env["FILE"]), []byte("not the release's"))
	command(t, other, "tar", "-czf", filepath.Join(b.work, "ccy-release", "ccy-0.0.0.tar.gz"), "files")
}

func TestTheDocumentedTakeScriptWritesNothingFromAReleaseThatDoesNotCheckOut(t *testing.T) {
	take := documented(t, "take")

	for name, change := range map[string]func(*testing.T, built){
		"an altered tarball": func(t *testing.T, b built) {
			t.Helper()
			b.spoil(t, "ccy-9.9.9.tar.gz")
		},
		"a bad signature": func(t *testing.T, b built) {
			t.Helper()
			b.spoil(t, "sha256sums.txt")
		},
		"another version": func(t *testing.T, b built) {
			t.Helper()
			b.env["version"] = "v9.9.8"
		},
		"only another tarball": func(t *testing.T, b built) {
			t.Helper()
			b.another(t)

			if err := os.Remove(filepath.Join(b.work, "ccy-release", "ccy-9.9.9.tar.gz")); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			b := buildRelease(t)
			change(t, b)

			if out, err := b.run(t, take); err == nil {
				t.Errorf("take succeeded: %s", out)
			}

			if _, err := rootfs.Stat(filepath.Join(b.work, b.env["FILE"])); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("the file was written: %v", err)
			}
		})
	}
}

func TestTheDocumentedTakeScriptReadsTheTarballTheSumsList(t *testing.T) {
	b := buildRelease(t)
	b.another(t)

	if out, err := b.run(t, documented(t, "take")); err != nil {
		t.Fatalf("take: %v: %s", err, out)
	}

	taken, err := rootfs.ReadFile(filepath.Join(b.work, b.env["FILE"]))
	if err != nil {
		t.Fatal(err)
	}

	want, err := rootfs.ReadFile(filepath.Join(modroot.Dir(t), b.env["FILE"]))
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(taken, want) {
		t.Errorf("the file taken is not the release's: %q", taken)
	}
}

func TestTheDocumentedScriptsRunAgainstABuiltRelease(t *testing.T) {
	b := buildRelease(t)

	if out, err := b.run(t, documented(t, "take")); err != nil {
		t.Fatalf("take: %v: %s", err, out)
	}

	taken, err := rootfs.ReadFile(filepath.Join(b.work, b.env["FILE"]))
	if err != nil {
		t.Fatal(err)
	}

	verify := documented(t, "verify")
	if out, err := b.run(t, verify); err != nil || !strings.Contains(out, "files match") {
		t.Fatalf("verify: %v: %s", err, out)
	}

	// The same script fails on an install one file of which was altered.
	put(t, filepath.Join(b.env["CC_LIB"], "cc"), append(taken, '#'))

	if out, err := b.run(t, verify); err == nil || !strings.Contains(out, "differs from the release") {
		t.Errorf("verify of an altered install: %v: %s", err, out)
	}
}

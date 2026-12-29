package ccylaunch

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
)

// infoWorld is the real launcher run from a folder that is no repository, with HOME at a scratch
// home and the container engine replaced by a stub that records each call and refuses it, so no real
// engine, image or credential is touched. The bash launcher is run as the checkout has it; the Go
// front is built from the checkout, with a copy of that launcher and its libraries beside it as
// claude-yolo.bash and lib/, and the launcher's own release linked in.
type infoWorld struct {
	t         *testing.T
	root      string
	notARepo  string
	home      string
	bin       string
	calls     string
	launcher  string
	version   string
	frontDir  string
	frontPath string
}

var launcherVersion = regexp.MustCompile(`(?m)^CCY_VERSION="([^"]+)"`)

func newInfoWorld(t *testing.T) *infoWorld {
	t.Helper()

	launcher := filepath.Join(launcherDir(t), "claude-yolo")
	m := launcherVersion.FindStringSubmatch(fileText(t, launcher))

	if m == nil {
		t.Fatal("claude-yolo carries no CCY_VERSION")
	}

	root := t.TempDir()
	w := &infoWorld{
		t: t, root: root, launcher: launcher, version: m[1],
		notARepo: filepath.Join(root, "not-a-repo"), home: filepath.Join(root, "home"),
		bin: filepath.Join(root, "bin"), calls: filepath.Join(root, "engine-calls"), frontDir: filepath.Join(root, "front"),
	}

	for _, d := range []string{
		w.notARepo, w.bin, w.frontDir, filepath.Join(w.home, ".config", "systemd", "user"),
		filepath.Join(w.home, ".claude-tokens", "ccy", "tokens"),
	} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	if err := rootfs.WriteFile(filepath.Join(w.home, ".config", "systemd", "user", "agents.slice"), []byte("[Slice]\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// The engine stub: each call recorded, each refused, so --help takes its "image not built" branch.
	stub := "#!/usr/bin/env bash\nprintf '%s\\n' \"$*\" >>" + w.calls + "\necho 'Error: claude-yolo:latest: image not known' >&2\nexit 1\n"
	if err := rootfs.WriteFile(filepath.Join(w.bin, "podman"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}

	// One token fixture so --list-tokens has something to list; only the file's name is read.
	if err := rootfs.WriteFile(filepath.Join(w.home, ".claude-tokens", "ccy", "tokens", "fixture."+day(t, 365)+".token"),
		[]byte(placeholderToken), 0o600); err != nil {
		t.Fatal(err)
	}

	w.buildFront()

	return w
}

func (w *infoWorld) buildFront() {
	w.t.Helper()

	if err := os.CopyFS(filepath.Join(w.frontDir, "lib"), os.DirFS(filepath.Join(launcherDir(w.t), "lib"))); err != nil {
		w.t.Fatal(err)
	}

	bash := fileText(w.t, w.launcher)
	if err := rootfs.WriteFile(filepath.Join(w.frontDir, "claude-yolo.bash"), []byte(bash), 0o755); err != nil {
		w.t.Fatal(err)
	}

	w.frontPath = filepath.Join(w.frontDir, "claude-yolo")

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Build)
	defer cancel()

	build := exec.CommandContext(ctx, "go", "build", "-trimpath", "-buildvcs=false",
		"-ldflags", "-X github.com/LongTermSupport/lts-agentic-ccy/version.release=v"+w.version,
		"-o", w.frontPath, "./cmd/claude-yolo")
	build.Dir = modroot.Dir(w.t)

	if raw, err := build.CombinedOutput(); err != nil {
		w.t.Fatalf("go build claude-yolo: %v\n%s", err, raw)
	}
}

type infoRun struct {
	out, err string
	code     int
}

// ccy runs argv from the folder that is no repository, with an environment of its own.
func (w *infoWorld) ccy(extraEnv []string, argv ...string) infoRun {
	w.t.Helper()

	ctx, cancel := context.WithTimeout(w.t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = w.notARepo
	cmd.Env = append([]string{
		"HOME=" + w.home, "PATH=" + w.bin + ":" + os.Getenv("PATH"), "CCY_CONTAINER_ENGINE=podman",
		"XDG_CONFIG_HOME=" + filepath.Join(w.home, ".config"), "CCY_MEMORY_MAX=4g",
	}, extraEnv...)

	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	res := infoRun{}

	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			w.t.Fatalf("%v did not run: %v", argv, err)
		}

		if ctx.Err() != nil {
			w.t.Fatalf("%v did not end in time\nstdout %q\nstderr %q", argv, out.String(), errOut.String())
		}

		res.code = exit.ExitCode()
	}

	res.out, res.err = out.String(), errOut.String()

	return res
}

func (w *infoWorld) untouched() bool {
	w.t.Helper()

	entries, err := os.ReadDir(w.notARepo)
	if err != nil {
		w.t.Fatal(err)
	}

	return len(entries) == 0
}

// launchers are the two ways in a checkout is run: the bash launcher itself and the Go front.
func (w *infoWorld) launchers() map[string][]string {
	return map[string][]string{"bash": {"bash", w.launcher}, "front": {w.frontPath}}
}

// An option that only prints and exits operates on no project, so it needs none: --version, -v,
// --help, -h and a bare --list-tokens work from any folder, and write nothing into it.
func TestInformationalOptionsWorkOutsideARepository(t *testing.T) {
	t.Parallel()

	w := newInfoWorld(t)
	notRepo := "Not in a git repository"

	for name, base := range w.launchers() {
		for _, flag := range []string{"--version", "-v", "--help", "-h", "--list-tokens"} {
			got := w.ccy(nil, append(append([]string{}, base...), flag)...)
			label := name + " " + flag

			if got.code != 0 || strings.Contains(got.err, notRepo) || !w.untouched() {
				t.Errorf("%s: exit %d, stderr %q, folder untouched %v; want 0, no repository complaint, nothing written", label, got.code, got.err, w.untouched())

				continue
			}

			switch flag {
			case "-v":
				mustSayAll(t, label, got.out, "ccy version "+w.version, "Hash: ")
			case "--version":
				// The bash launcher says its version and integrity hash; the front answers with the release
				// it was built from, before anything else.
				if name == "bash" {
					mustSayAll(t, label, got.out, "ccy version "+w.version, "Hash: ")
				} else if strings.TrimSpace(got.out) != "v"+w.version {
					t.Errorf("%s: %q, want the release v%s alone", label, got.out, w.version)
				}
			case "--help", "-h":
				mustSayAll(t, label, got.out, "Usage: ccy [OPTIONS] [CLAUDE_ARGS...]", "Container image not built yet")
			case "--list-tokens":
				mustSayAll(t, label, got.out, "fixture")
			}
		}
	}
}

// Anything that starts or changes a session keeps the repository-root check: a bare launch, a launch
// with a claude argument, an option that changes a project, and --list-tokens alongside a launch
// option (the exemption is for the option on its own).
func TestAnythingThatOperatesOnAProjectStillNeedsARepositoryRoot(t *testing.T) {
	t.Parallel()

	w := newInfoWorld(t)

	for name, base := range w.launchers() {
		for _, args := range [][]string{nil, {"--rebuild"}, {"--prevent"}, {"--custom"}, {"--list-tokens", "--engine", "podman"}, {"fix the bug"}} {
			got := w.ccy(nil, append(append([]string{}, base...), args...)...)
			label := name + " ccy " + strings.Join(args, " ")

			if got.code != 1 || !strings.Contains(got.err, "Not in a git repository root directory") || !w.untouched() {
				t.Errorf("%s: exit %d, stderr %q, folder untouched %v; want 1 naming the repository-root error, nothing written",
					label, got.code, got.err, w.untouched())
			}
		}
	}

	// Nothing reached a container engine beyond --help's image probe.
	calls := ""
	if raw, err := rootfs.ReadFile(w.calls); err == nil {
		calls = string(raw)
	} else if !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}

	for _, line := range strings.Split(strings.TrimSpace(calls), "\n") {
		if line != "" && line != "image inspect claude-yolo:latest" {
			t.Errorf("an engine call beyond the image probe: %q", line)
		}
	}
}

// CCY_LEGACY sends even --version to the bash launcher beside the front: -v's answer. With that
// launcher gone, a hand-over fails and names the path, never silently.
func TestTheFrontHandsOverToTheBashBesideItAndNamesItWhenItIsGone(t *testing.T) {
	t.Parallel()

	w := newInfoWorld(t)

	// The release front answers --version with its tag even under CCY_LEGACY, and -v is always the
	// bash's, so neither proves the hand-over. --token-usage does: only the front answers it, and
	// the bash it is handed to refuses it, saying so.
	got := w.ccy([]string{"CCY_LEGACY=1"}, w.frontPath, "-v")
	if got.code != 0 {
		t.Fatalf("CCY_LEGACY=1 ccy -v: exit %d, stderr %q", got.code, got.err)
	}

	mustSayAll(t, "CCY_LEGACY=1 ccy -v", got.out, "ccy version "+w.version)

	for _, legacy := range []string{"CCY_LEGACY=1", "CCY_LEGACY=yes"} {
		got = w.ccy([]string{legacy}, w.frontPath, "--token-usage")
		if got.code != 1 || !strings.Contains(got.err, "ccy --token-usage is answered by the Go front") || !strings.Contains(got.err, "run it without CCY_LEGACY") {
			t.Errorf("%s ccy --token-usage is not handed to the bash that refuses it: exit %d, stderr %q", legacy, got.code, got.err)
		}
	}

	for _, off := range []string{"CCY_LEGACY=", "CCY_LEGACY=0"} {
		got = w.ccy([]string{off}, w.frontPath, "--token-usage")
		if strings.Contains(got.err, "is answered by the Go front") {
			t.Errorf("%s is read as legacy: stderr %q", off, got.err)
		}
	}

	bash := filepath.Join(w.frontDir, "claude-yolo.bash")
	if err := os.Remove(bash); err != nil {
		t.Fatal(err)
	}

	got = w.ccy(nil, w.frontPath, "--token", "work")
	if got.code != 1 || !strings.Contains(got.err, bash) {
		t.Fatalf("with no bash launcher beside it: exit %d, stderr %q, want 1 naming %s", got.code, got.err, bash)
	}
}

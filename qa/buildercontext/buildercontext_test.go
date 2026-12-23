package buildercontext_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/buildercontext"
	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/proc"
)

// Issue 161: the image's builder stage archives a list of paths from the pinned commit and builds
// ccy-start-claude from only those. The list is a hand copy of the Go that command imports, so an
// import added outside it breaks every image build while nothing else fails. The gate builds the
// command from exactly the archived paths, so the next such import fails in QA.

const archiveDockerfile = `FROM golang AS ccy-builder
RUN set -eu; \
    git -C /repo fetch -q --depth 1 origin "${CCY_SOURCE_COMMIT}"; \
    mkdir /src; \
    git -C /repo archive FETCH_HEAD -- go.mod go.sum cmd/ccy-start-claude cmd/ccy-defect-report internal/ccystart internal/defectreport version | tar -x -C /src
WORKDIR /src
RUN set -eu; \
    go build -trimpath -buildvcs=false -o /out/ccy-start-claude ./cmd/ccy-start-claude; \
    go build -trimpath -buildvcs=false -o /out/ccy-defect-report ./cmd/ccy-defect-report
`

// An archived package the image-version rules do not watch can change with no version bump, and
// hosts keep the image built before the change.
// A build cut short has not shown that the archived paths build.
func TestABuildCutShortIsNotAPass(t *testing.T) {
	root := repo(t, archiveDockerfile)
	run := &builder{result: proc.Result{Leftover: true}}
	var out, errOut bytes.Buffer
	code := buildercontext.Run(context.Background(), run, root, &out, &errOut)
	if code != buildercontext.ExitCannotRun || !strings.Contains(errOut.String(), "holding its output") {
		t.Fatalf("exit %d, out %q, err %q", code, out.String(), errOut.String())
	}
}

func TestAnArchivedPackageTheImageRulesDoNotWatchIsRefused(t *testing.T) {
	root := repo(t, strings.ReplaceAll(archiveDockerfile, "internal/ccystart", "internal/ccystart internal/unwatched"))
	path := filepath.Join(root, "internal/unwatched/u.go")

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte("package unwatched\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	run := &builder{}

	var out, errOut bytes.Buffer
	if code := buildercontext.Run(context.Background(), run, root, &out, &errOut); code != buildercontext.ExitFailure {
		t.Fatalf("exit %d, want the failure code: %s", code, errOut.String())
	}

	for _, says := range []string{"internal/unwatched", "ImagePaths", "ContainerPaths"} {
		if !strings.Contains(errOut.String(), says) {
			t.Errorf("stderr %q does not say %q", errOut.String(), says)
		}
	}
}

// builder is a proc.Runner that records every command it is given and answers each with result;
// staged is what the directory of the last one held.
type builder struct {
	cmd    proc.Cmd
	argvs  [][]string
	result proc.Result
	staged []string
}

func (b *builder) Run(_ context.Context, cmd proc.Cmd) (proc.Result, error) {
	b.cmd = cmd
	b.argvs = append(b.argvs, cmd.Argv)
	b.staged = nil

	err := filepath.WalkDir(cmd.Dir, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}

		rel, err := filepath.Rel(cmd.Dir, path)
		b.staged = append(b.staged, rel)

		return err
	})

	return b.result, err
}

func repo(t *testing.T, dockerfile string) string {
	t.Helper()

	root := t.TempDir()
	files := map[string]string{
		buildercontext.DockerfilePath:             dockerfile,
		"go.mod":                                  "module m\n",
		"go.sum":                                  "",
		"version":                                 "1\n",
		"cmd/ccy-start-claude/main.go":            "package main\n",
		"cmd/ccy-defect-report/main.go":           "package main\n",
		"internal/ccystart/a.go":                  "package ccystart\n",
		"internal/defectreport/d.go":              "package defectreport\n",
		"internal/launchpolicy/p.go":              "package launchpolicy\n",
		"files/var/local/claude-yolo/claude-yolo": "#!/bin/bash\n",
	}

	for name, text := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return root
}

// The stage runs through `go -C qa`, so the command starts one directory below the repository.
func TestTheRepositoryRootIsFoundFromASubdirectory(t *testing.T) {
	root := repo(t, archiveDockerfile)
	below := filepath.Join(root, "qa", "deeper")

	if err := os.MkdirAll(below, 0o750); err != nil {
		t.Fatal(err)
	}

	got, err := buildercontext.FindRoot(below)
	if err != nil || got != root {
		t.Fatalf("got %q, %v, want %q", got, err, root)
	}

	if _, err := buildercontext.FindRoot(t.TempDir()); err == nil {
		t.Fatal("a directory outside any repository was given a root")
	}
}

func TestArchivePathsAreWhatTheDockerfileArchives(t *testing.T) {
	got, err := buildercontext.ArchivePaths(archiveDockerfile)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"go.mod", "go.sum", "cmd/ccy-start-claude", "cmd/ccy-defect-report", "internal/ccystart", "internal/defectreport", "version"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

// The commands that are checked are the ones the Dockerfile builds, read from its own go build
// lines, so a command added to the build is checked without a second list to keep.
func TestBuildTargetsAreTheCommandsTheDockerfileBuilds(t *testing.T) {
	got, err := buildercontext.BuildTargets(archiveDockerfile)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"./cmd/ccy-start-claude", "./cmd/ccy-defect-report"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}

	if _, err := buildercontext.BuildTargets("FROM scratch\n# go build is mentioned in a comment\n"); err == nil {
		t.Fatal("a Dockerfile that builds nothing was accepted")
	}
}

func TestADockerfileWithNoArchiveLineIsAnError(t *testing.T) {
	if _, err := buildercontext.ArchivePaths("FROM scratch\n"); err == nil {
		t.Fatal("no archive line was accepted")
	}
}

func TestTheCommandIsBuiltFromOnlyTheArchivedPaths(t *testing.T) {
	root := repo(t, archiveDockerfile)
	run := &builder{}

	var out, errOut bytes.Buffer
	if code := buildercontext.Run(context.Background(), run, root, &out, &errOut); code != buildercontext.ExitOK {
		t.Fatalf("exit %d: %s", code, errOut.String())
	}

	want := []string{
		"cmd/ccy-defect-report/main.go", "cmd/ccy-start-claude/main.go", "go.mod", "go.sum",
		"internal/ccystart/a.go", "internal/defectreport/d.go", "version",
	}
	slices.Sort(run.staged)

	if !slices.Equal(run.staged, want) {
		t.Fatalf("staged %q, want %q: a path the Dockerfile does not archive must not be there", run.staged, want)
	}

	wantArgvs := [][]string{
		{"go", "build", "-o", os.DevNull, "./cmd/ccy-start-claude"},
		{"go", "build", "-o", os.DevNull, "./cmd/ccy-defect-report"},
	}
	if !slices.EqualFunc(run.argvs, wantArgvs, slices.Equal[[]string]) {
		t.Fatalf("argvs %q, want one build for each command the Dockerfile builds: %q", run.argvs, wantArgvs)
	}

	for _, env := range []string{"GOTOOLCHAIN=local", "CGO_ENABLED=0", "GOFLAGS=-mod=readonly"} {
		if !slices.Contains(run.cmd.Env, env) {
			t.Errorf("the build runs without %s: %q", env, run.cmd.Env)
		}
	}

	if _, err := os.Stat(run.cmd.Dir); err == nil {
		t.Errorf("the staged directory %s was left behind", run.cmd.Dir)
	}
}

func TestABuildThatFailsIsRefusedWithTheCompilersWordsAndTheFix(t *testing.T) {
	root := repo(t, archiveDockerfile)
	run := &builder{result: proc.Result{Code: 1, Stderr: "no required module provides package x/internal/launchpolicy\n"}}

	var out, errOut bytes.Buffer
	if code := buildercontext.Run(context.Background(), run, root, &out, &errOut); code != buildercontext.ExitFailure {
		t.Fatalf("exit %d, want the failure code", code)
	}

	for _, says := range []string{"launchpolicy", "git archive", buildercontext.DockerfilePath, "cmd/ccy-start-claude"} {
		if !strings.Contains(errOut.String(), says) {
			t.Errorf("stderr %q does not say %q", errOut.String(), says)
		}
	}
}

func TestAnArchivedPathThatIsNotInTheRepositoryCannotRun(t *testing.T) {
	root := repo(t, strings.ReplaceAll(archiveDockerfile, "internal/ccystart", "internal/gone"))

	var out, errOut bytes.Buffer
	if code := buildercontext.Run(context.Background(), &builder{}, root, &out, &errOut); code != buildercontext.ExitCannotRun {
		t.Fatalf("exit %d, want cannot-run: %s", code, errOut.String())
	}

	if !strings.Contains(errOut.String(), "internal/gone") {
		t.Errorf("stderr %q does not name the path", errOut.String())
	}
}

func TestAnArchivedPathOutsideTheRepositoryIsRefused(t *testing.T) {
	root := repo(t, strings.ReplaceAll(archiveDockerfile, "internal/ccystart", "../outside"))

	var out, errOut bytes.Buffer
	if code := buildercontext.Run(context.Background(), &builder{}, root, &out, &errOut); code != buildercontext.ExitCannotRun {
		t.Fatalf("exit %d, want cannot-run: %s", code, errOut.String())
	}
}

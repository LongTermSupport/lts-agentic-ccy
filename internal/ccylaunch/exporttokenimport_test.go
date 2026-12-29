package ccylaunch

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/testbound"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// These tests run the import script --export-token prints, as a person pastes it on the target
// machine. A name launches with its earliest-dated file, so an old file left beside an imported
// renewal shadows it: the script lists the other <name>.<date>.token files and removes them only
// on a yes. The token in it is a placeholder, and no failure message prints it.

const (
	importedFile = "work.2030-09-01.token"
	importedMark = "secret-" + importedFile
	olderOne     = "work.2029-12-01.token"
	olderTwo     = "work.2029-10-01.token"
)

// untouchedByImport are files of the target pool the script must never remove: undated, not a
// token file, another name, a name that only starts with this one.
func untouchedByImport() []string {
	return []string{
		"work.backup.token", olderOne + ".bak", "workx.2029-12-01.token", "other.2029-12-01.token",
		"work.extra.2029-12-01.token",
	}
}

// importScript is the script --export-token work prints off a terminal, written to a file.
func importScript(t *testing.T) string {
	t.Helper()

	r := repoRun(t, []string{importedFile}, "--export-token", "work")
	r.answered(t, term.ExitOK)

	path := filepath.Join(t.TempDir(), "import.bash")
	if err := rootfs.WriteFile(path, []byte(strings.TrimPrefix(r.stdout.String(), creatingGitignore)), 0o600); err != nil {
		t.Fatal(err)
	}

	return path
}

// The person pasting the script reads how to remove the old files without being asked.
func TestTheImportScriptsHeaderNamesTheChoiceThatRemovesTheOthers(t *testing.T) {
	t.Parallel()

	raw, err := rootfs.ReadFile(importScript(t))
	if err != nil {
		t.Fatal(err)
	}

	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "#") && strings.Contains(line, "CCY_TOKEN_IMPORT_REMOVE_OTHERS=1") {
			return
		}
	}

	t.Error("no comment line of the script names CCY_TOKEN_IMPORT_REMOVE_OTHERS=1")
}

// importTarget is a home whose pool already holds two older files of the name and the files the
// script must not touch.
func importTarget(t *testing.T) (home, pool string) {
	t.Helper()

	home = t.TempDir()
	pool = filepath.Join(home, ".claude-tokens", "ccy", "tokens")

	if err := os.MkdirAll(pool, 0o700); err != nil {
		t.Fatal(err)
	}

	for _, name := range append(untouchedByImport(), olderOne, olderTwo) {
		if err := rootfs.WriteFile(filepath.Join(pool, name), []byte("placeholder-existing\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return home, pool
}

type imported struct {
	code int
	out  string
}

// runImport pastes the script: with no terminal, or, when answer is not nil, on a terminal that
// answers the prompt with it. choice, when not empty, is CCY_TOKEN_IMPORT_REMOVE_OTHERS.
func runImport(t *testing.T, script, home, choice string, answer *string) imported {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), testbound.Wait)
	defer cancel()

	cmd := exec.CommandContext(ctx, "bash", script)
	if answer != nil {
		cmd = exec.CommandContext(ctx, "script", "-qec", "bash "+shellQuote(script), "/dev/null")
		cmd.Stdin = strings.NewReader(*answer + "\n")
	}

	cmd.Env = []string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}
	if choice != "" {
		cmd.Env = append(cmd.Env, "CCY_TOKEN_IMPORT_REMOVE_OTHERS="+choice)
	}

	raw, err := cmd.CombinedOutput()
	got := imported{out: strings.ReplaceAll(string(raw), "\r", "")}

	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || ctx.Err() != nil {
			t.Fatalf("the import script did not run to an end: %v", err)
		}

		got.code = exit.ExitCode()
	}

	if strings.Contains(got.out, importedMark) {
		t.Fatalf("the import script printed the token:\n%s", strings.ReplaceAll(got.out, importedMark, "<token>"))
	}

	return got
}

func poolNames(t *testing.T, pool string) []string {
	t.Helper()

	entries, err := os.ReadDir(pool)
	if err != nil {
		t.Fatal(err)
	}

	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}

	return names
}

func wantPool(t *testing.T, pool string, names ...string) {
	t.Helper()

	slices.Sort(names)

	if got := poolNames(t, pool); !slices.Equal(got, names) {
		t.Errorf("the pool holds %q, want %q", got, names)
	}
}

func TestTheImportScriptRemovesOnlyTheOtherDatedFilesOfTheNameOnAYes(t *testing.T) {
	t.Parallel()

	script := importScript(t)
	yes := "y"

	for name, c := range map[string]struct {
		choice string
		answer *string
	}{
		"CCY_TOKEN_IMPORT_REMOVE_OTHERS=1": {choice: "1"},
		"y at the prompt":                  {answer: &yes},
	} {
		home, pool := importTarget(t)

		got := runImport(t, script, home, c.choice, c.answer)
		if got.code != 0 {
			t.Errorf("%s: exit %d\n%s", name, got.code, got.out)
		}

		wantPool(t, pool, append(untouchedByImport(), importedFile)...)

		for _, removed := range []string{olderOne, olderTwo} {
			if !strings.Contains(got.out, "Removed "+removed) {
				t.Errorf("%s: does not say it removed %s:\n%s", name, removed, got.out)
			}
		}

		held, err := rootfs.ReadFile(filepath.Join(pool, importedFile))
		if err != nil {
			t.Fatal(err)
		}

		if strings.TrimSpace(string(held)) != importedMark {
			t.Errorf("%s: the imported file does not hold the token", name)
		}
	}
}

func TestTheImportScriptKeepsEverythingUnlessTheAnswerIsYes(t *testing.T) {
	t.Parallel()

	script := importScript(t)
	no, enter := "n", ""

	for name, c := range map[string]struct {
		choice string
		answer *string
		says   []string
	}{
		"CCY_TOKEN_IMPORT_REMOVE_OTHERS=0": {choice: "0", says: []string{"  " + olderTwo, "Kept them."}},
		"no terminal to ask":               {says: []string{"No terminal to ask, so they were kept"}},
		"n at the prompt":                  {answer: &no, says: []string{"Remove them? [y/N]"}},
		"Enter at the prompt":              {answer: &enter, says: []string{"Remove them? [y/N]"}},
	} {
		home, pool := importTarget(t)

		got := runImport(t, script, home, c.choice, c.answer)
		if got.code != 0 {
			t.Errorf("%s: exit %d\n%s", name, got.code, got.out)
		}

		wantPool(t, pool, append(untouchedByImport(), importedFile, olderOne, olderTwo)...)

		for _, want := range c.says {
			if !strings.Contains(got.out, want) {
				t.Errorf("%s: does not say %q:\n%s", name, want, got.out)
			}
		}
	}
}

func TestTheImportScriptRefusesAnUnknownChoiceBeforeItWritesAnything(t *testing.T) {
	t.Parallel()

	home, pool := importTarget(t)

	got := runImport(t, importScript(t), home, "maybe", nil)
	if got.code != int(term.ExitUsage) {
		t.Errorf("exit %d, want %d\n%s", got.code, term.ExitUsage, got.out)
	}

	wantPool(t, pool, append(untouchedByImport(), olderOne, olderTwo)...)
}

func TestTheImportScriptAsksNothingWhereTheNameHasNoOtherFile(t *testing.T) {
	t.Parallel()

	home := t.TempDir()

	got := runImport(t, importScript(t), home, "", nil)
	if got.code != 0 || strings.Contains(got.out, "Other files") || strings.Contains(got.out, "Kept them") {
		t.Errorf("exit %d:\n%s", got.code, got.out)
	}

	wantPool(t, filepath.Join(home, ".claude-tokens", "ccy", "tokens"), importedFile)
}

// A name the pool's file names cannot carry is not exported by the launcher's export_token.
func TestANameOutsideTheGrammarIsNotExported(t *testing.T) {
	t.Parallel()

	lib := filepath.Join(launcherDir(t), "lib")
	fileText(t, filepath.Join(lib, "token-management.bash"))

	pool := t.TempDir()
	if err := rootfs.WriteFile(filepath.Join(pool, "bad.name.2030-09-01.token"), []byte("placeholder\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got := runBash(t, "source \"$1/common-pure.bash\" || exit 90\nsource \"$1/token-management.bash\" || exit 91\nexport_token \"$2\" bad.name\n", lib, pool)
	if got.code != 1 || strings.Contains(got.stdout, "CCYTOKEN") {
		t.Errorf("exit %d, stdout %q, stderr %q: want a refusal and no script", got.code, got.stdout, got.stderr)
	}
}

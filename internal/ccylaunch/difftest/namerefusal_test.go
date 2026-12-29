package difftest

import (
	"os"
	"strings"
	"testing"
)

// issue 225: a refusal about a token name never repeats the word it was given, which may be a
// token's value, and writes no token file for it. The engine, SSH key and --compose refusals are
// left to repeat their words: those are not token names.
func TestARefusedTokenNameIsNeverRepeated(t *testing.T) {
	t.Parallel()
	m := loadMatrix(t)
	words := map[string]string{
		"prefixed":   tokenValue("canary"),
		"unprefixed": "canary" + strings.Repeat("Q", tokenLen-len("canary")),
		"pasted":     "canary pasted/word",
	}
	flags := map[string]func(string) []string{
		"token":        func(w string) []string { return []string{"--token", w} },
		"token path":   func(w string) []string { return []string{"--token", "/nowhere/" + w} },
		"export-token": func(w string) []string { return []string{"--export-token", w} },
		"update-token": func(w string) []string { return []string{"--update-token=" + w} },
	}
	for path, at := range refusingLaunchers(t) {
		for flag, args := range flags {
			for shape, word := range words {
				t.Run(path+"/"+flag+"/"+shape, func(t *testing.T) {
					t.Parallel()
					got := refused(t, m, at, scenario{Args: args(word)})
					repeats(t, got.stdout+got.stderr)
					repeats(t, strings.Join(got.files, "\n"))
				})
			}
		}
	}
}

// A file whose own name is no token name: the glob finds it, and the refusal still does not
// repeat the word. The listing names the files of the pool, so only stderr is judged. The two
// launchers say it differently (ccylaunch F13).
func TestAFileNamedByARefusedWordIsNotNamedByTheRefusal(t *testing.T) {
	t.Parallel()
	m := loadMatrix(t)
	odd := fileSpec{
		Path: "home/.claude-tokens/ccy/tokens/canary.x.2030-06-01.token", Content: "{token:work}", Mode: "0600",
	}
	for path, at := range refusingLaunchers(t) {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			got := refused(t, m, at, scenario{Args: []string{"--export-token", "canary.x"}, Files: []fileSpec{odd}})
			repeats(t, got.stderr)
			want := map[string]string{
				"bash":  "That token name is not letters, digits, _ and - only",
				"front": "No token found with that name",
			}[path]
			if !strings.Contains(got.stderr, want) {
				t.Errorf("stderr %q, want it to say %q", got.stderr, want)
			}
		})
	}
}

// refusingLaunchers are the bash launcher and, unless LAUNCHER names another program, the front.
func refusingLaunchers(t *testing.T) map[string]string {
	t.Helper()
	launchers := map[string]string{"bash": installBash(t, nil)}
	if os.Getenv("LAUNCHER") == "" {
		launchers["front"] = installFront(t, nil)
	}
	return launchers
}

// refused runs sc where one stored token exists, and requires it to fail.
func refused(t *testing.T, m matrix, at string, sc scenario) outcome {
	t.Helper()
	sc.Name, sc.Worlds = "refused-name", []string{"common", "podman", "token"}
	// The answers a renewal asks for, so one that is not refused gets as far as writing its file.
	sc.Stdin = "\n" + tokenValue("new") + "\n"
	sc.Rules = []rule{{Tool: "podman", Args: []string{
		"run", "-it", "--rm", "--cgroup-parent", "agents.slice", "--pids-limit", "16384",
		"--memory", "8192m", "--memory-reservation", "6144m",
	}}}
	got := runScenario(t, m, launcher{path: at}, sc)
	if got.exit == 0 {
		t.Errorf("exit 0 for a word that is no token's name")
	}
	return got
}

// repeats fails the test when text holds the refused word, without printing the text.
func repeats(t *testing.T, text string) {
	t.Helper()
	if strings.Contains(text, "canary") {
		t.Errorf("the refused word was repeated")
	}
}

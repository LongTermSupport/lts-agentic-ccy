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
	paths := map[string]string{"bash": installBash(t, nil)}
	if os.Getenv("LAUNCHER") == "" {
		paths["front"] = installFront(t, nil)
	}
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
	// A file whose own name is no token name: the glob finds it, and the refusal still does not
	// repeat the word.
	odd := fileSpec{
		Path: "home/.claude-tokens/ccy/tokens/canary.x.2030-06-01.token", Content: "{token:work}", Mode: "0600",
	}
	for path, at := range paths {
		t.Run(path+"/export-token/a file of the word", func(t *testing.T) {
			t.Parallel()
			got := runScenario(t, m, launcher{path: at}, scenario{
				Name: "refused-name-file", Args: []string{"--export-token", "canary.x"},
				Worlds: []string{"common", "podman", "token"}, Files: []fileSpec{odd},
			})
			if got.exit == 0 {
				t.Errorf("exit 0 for a word that is no token's name")
			}
			// The listing names the files of the pool, this one among them; the refusal may not.
			if strings.Contains(got.stderr, "canary") {
				t.Errorf("the refused word was repeated (exit %d)", got.exit)
			}
		})
		for flag, args := range flags {
			for shape, word := range words {
				t.Run(path+"/"+flag+"/"+shape, func(t *testing.T) {
					t.Parallel()
					got := runScenario(t, m, launcher{path: at}, scenario{
						Name: "refused-name", Args: args(word), Worlds: []string{"common", "podman", "token"},
					})
					if got.exit == 0 {
						t.Errorf("exit 0 for a word that is no token's name")
					}
					if strings.Contains(got.stdout+got.stderr, "canary") {
						t.Errorf("the refused word was repeated (exit %d)", got.exit)
					}
					for _, f := range got.files {
						if strings.Contains(f, "canary") {
							t.Errorf("a file was written for the refused word")
						}
					}
				})
			}
		}
	}
}

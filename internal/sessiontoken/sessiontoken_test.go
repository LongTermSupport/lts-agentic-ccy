package sessiontoken

import (
	"bytes"
	"errors"
	"strings"
	"testing"
)

// Credential-shaped fixtures, assembled here so no literal in the source is one.
var (
	anthropicShaped = "sk-ant-" + "oat01-" + strings.Repeat("f", 30)
	githubShaped    = "ghp" + "_" + strings.Repeat("f", 30)
	patShaped       = "github_pat" + "_" + strings.Repeat("f", 30)
)

func env(value string, set bool) func(string) string {
	return func(name string) string {
		if set && name == EnvName {
			return value
		}

		return ""
	}
}

func TestANameInTheEnvironmentIsTheName(t *testing.T) {
	for _, name := range []string{"work", "team-a_2", "A", "x1"} {
		got, err := Name(env(name, true))
		if err != nil || got != name {
			t.Errorf("%q: %q, %v", name, got, err)
		}
	}
}

func TestAnythingButAPlainShortNameIsNoSource(t *testing.T) {
	for name, value := range map[string]string{
		"unset":              "",
		"a date part left":   "work.2026-12-31",
		"a file name":        "work.2026-12-31.token",
		"a path":             "/home/person/tokens/work.token",
		"a relative path":    "../work",
		"a space":            "my token",
		"a newline":          "work\nsecond",
		"a trailing newline": "work\n",
		"too long":           strings.Repeat("a", 49),
		"an anthropic key":   anthropicShaped,
		"a github token":     githubShaped,
		"a fine-grained pat": patShaped,
	} {
		got, err := Name(env(value, true))
		if !errors.Is(err, ErrNoSource) || got != "" {
			t.Errorf("%s: %q, %v, want no-source", name, got, err)
		}
	}

	if _, err := Name(env("", false)); !errors.Is(err, ErrNoSource) {
		t.Errorf("an unset variable: %v", err)
	}
}

func TestTheNameIsAtMostTheLongestAllowed(t *testing.T) {
	if got, err := Name(env(strings.Repeat("a", 48), true)); err != nil || len(got) != 48 {
		t.Errorf("48 characters: %q, %v", got, err)
	}
}

func TestTheCommandPrintsOneLineAndNothingElse(t *testing.T) {
	var out, errOut bytes.Buffer

	if code := Run(nil, env("work", true), &out, &errOut); code != 0 || out.String() != "work\n" || errOut.Len() != 0 {
		t.Errorf("code %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}

func TestTheCommandFailsClosedAndNeverEchoesWhatItRefused(t *testing.T) {
	for name, value := range map[string]string{
		"unset":              "",
		"an anthropic key":   anthropicShaped,
		"a github token":     githubShaped,
		"a fine-grained pat": patShaped,
		"a path":             "/home/person/tokens/" + anthropicShaped + ".token",
	} {
		var out, errOut bytes.Buffer

		code := Run(nil, env(value, true), &out, &errOut)
		if code == 0 || out.Len() != 0 || errOut.String() != "no-source\n" {
			t.Errorf("%s: code %d, stdout %q, stderr %q, want a non-zero exit, no stdout and exactly no-source", name, code, out.String(), errOut.String())
		}

		if value != "" && (strings.Contains(out.String()+errOut.String(), value) || strings.Contains(out.String()+errOut.String(), "ff")) {
			t.Errorf("%s: the refused value reached the output: %q %q", name, out.String(), errOut.String())
		}
	}
}

func TestTheCommandTakesNoArguments(t *testing.T) {
	var out, errOut bytes.Buffer

	code := Run([]string{"--json"}, env("work", true), &out, &errOut)
	if code != 64 || out.Len() != 0 || errOut.String() != usageText {
		t.Errorf("code %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}

const usageText = "ccy-session-token-name: takes no arguments\n"

// The argument is where a person might paste a credential, so the refusal never echoes it.
func TestTheUsageErrorNeverEchoesAnArgument(t *testing.T) {
	for _, arg := range []string{anthropicShaped, githubShaped, patShaped, "work"} {
		var out, errOut bytes.Buffer

		code := Run([]string{arg}, env("work", true), &out, &errOut)
		if code != 64 || out.Len() != 0 || errOut.String() != usageText {
			t.Errorf("code %d, stdout %q, stderr %q", code, out.String(), errOut.String())
		}
	}
}

// The charset is what keeps a path out of the name.
func TestAPathShapedNameIsNoSource(t *testing.T) {
	for _, value := range []string{"a/b", "/", "work/", "..", "../work", "..work", ".work", "~", "~work", "~/work", `a\b`, "work."} {
		if got, err := Name(env(value, true)); !errors.Is(err, ErrNoSource) || got != "" {
			t.Errorf("%q: %q, %v", value, got, err)
		}
	}
}

// Every credential prefix, so a dropped one is red.
func TestEveryCredentialPrefixIsNoSource(t *testing.T) {
	for _, prefix := range []string{"sk-", "ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_", "glpat-"} {
		if got, err := Name(env(prefix+"abc123", true)); !errors.Is(err, ErrNoSource) || got != "" {
			t.Errorf("%q: %q, %v", prefix, got, err)
		}
	}
}

func TestAPrefixInAnyCaseIsNoSource(t *testing.T) {
	for _, value := range []string{"SK-" + strings.Repeat("F", 30), "Ghp_" + strings.Repeat("f", 30), "GITHUB_PAT_" + strings.Repeat("f", 30)} {
		if got, err := Name(env(value, true)); !errors.Is(err, ErrNoSource) || got != "" {
			t.Errorf("%q: %q, %v", value, got, err)
		}
	}
}

// The launcher sets this exact variable; the constant is not allowed to drift from it silently.
func TestTheVariableIsTheOneTheLauncherSets(t *testing.T) {
	if EnvName != "CCY_SESSION_TOKEN_NAME" {
		t.Errorf("EnvName is %q", EnvName)
	}
}

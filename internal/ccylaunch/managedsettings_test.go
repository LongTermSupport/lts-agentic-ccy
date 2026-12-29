package ccylaunch

import (
	"encoding/json"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The managed settings file outranks every other settings source, so a seat cannot loosen it and
// Claude Code reloads it when it changes (issue 217). It exists to take away the tools that wait on
// a person at a terminal, so it may only tighten: this test is the allowlist, and any other key, an
// allow rule, a permission mode or a bypass key fails it until someone argues for it here.
const managedSettingsFile = "managed-settings.json"

// managedDenied is every tool the file withdraws, each one a tool that waits on a person.
var managedDenied = []string{"AskUserQuestion", "EnterPlanMode", "ExitPlanMode"}

// managedEnv is the one thing the file sets in the environment: switches that turn something
// off (a prompt, a dialog, an update, a second Claude process), never one that grants anything.
var managedEnv = map[string]string{
	"DISABLE_AUTOUPDATER":                 "1",
	"CLAUDE_CODE_DISABLE_AGENT_VIEW":      "1",
	"CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY": "1",
}

type managedFile struct {
	Permissions map[string]json.RawMessage `json:"permissions"`
	Env         map[string]string          `json:"env"`
}

// managedProblems is every way the file's text is not exactly the allowed tightening: an empty
// result is a file that only tightens.
func managedProblems(raw string) []string {
	var top map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &top); err != nil {
		return []string{"it is not JSON: " + err.Error()}
	}

	var file managedFile
	if err := json.Unmarshal([]byte(raw), &file); err != nil {
		return []string{"it has the wrong shape: " + err.Error()}
	}

	var problems []string

	for _, key := range repeatedKeys(raw) {
		problems = append(problems, "the key "+key+" appears twice in one object: parsers disagree on which one counts")
	}

	for _, key := range slices.Sorted(maps.Keys(top)) {
		if key != "permissions" && key != "env" {
			problems = append(problems, "the top-level key "+key+" is not allowed: only permissions and env")
		}
	}

	for _, key := range slices.Sorted(maps.Keys(file.Permissions)) {
		if key != "deny" && key != "denyInsteadOfPrompting" {
			problems = append(problems, "permissions."+key+" is not allowed: only deny and denyInsteadOfPrompting (no allow, no mode, no bypass)")
		}
	}

	var deny []string
	if err := json.Unmarshal(file.Permissions["deny"], &deny); err != nil {
		problems = append(problems, "permissions.deny is not a list of names")
	}

	slices.Sort(deny)

	if !slices.Equal(deny, managedDenied) {
		problems = append(problems, fmt.Sprintf("permissions.deny is %v, want exactly %v", deny, managedDenied))
	}

	if string(file.Permissions["denyInsteadOfPrompting"]) != "true" {
		problems = append(problems, "permissions.denyInsteadOfPrompting is not true")
	}

	if len(file.Env) != len(managedEnv) {
		problems = append(problems, fmt.Sprintf("env holds %v, want exactly %v", file.Env, managedEnv))
	}

	for _, name := range slices.Sorted(maps.Keys(managedEnv)) {
		if got, want := file.Env[name], managedEnv[name]; got != want {
			problems = append(problems, fmt.Sprintf("env.%s is %q, want %q", name, got, want))
		}
	}

	return problems
}

// repeatedKeys is every key that appears twice in one object of raw, at any depth. encoding/json
// keeps the last of two equal keys; another parser may keep the first.
func repeatedKeys(raw string) []string {
	dec := json.NewDecoder(strings.NewReader(raw))

	var repeated []string

	// seen holds the keys of each open object, innermost last; a nil entry is an open array.
	var seen []map[string]bool

	expectKey := []bool{}

	for {
		tok, err := dec.Token()
		if err != nil {
			return repeated
		}

		switch v := tok.(type) {
		case json.Delim:
			switch v {
			case '{':
				seen, expectKey = append(seen, map[string]bool{}), append(expectKey, true)
			case '[':
				seen, expectKey = append(seen, nil), append(expectKey, false)
			default:
				seen, expectKey = seen[:len(seen)-1], expectKey[:len(expectKey)-1]
				markValueDone(expectKey, seen)
			}
		case string:
			top := len(seen) - 1
			if top >= 0 && seen[top] != nil && expectKey[top] {
				if seen[top][v] {
					repeated = append(repeated, v)
				}

				seen[top][v], expectKey[top] = true, false

				continue
			}

			markValueDone(expectKey, seen)
		default:
			markValueDone(expectKey, seen)
		}
	}
}

// markValueDone says the innermost open object has finished a value, so its next token is a key.
func markValueDone(expectKey []bool, seen []map[string]bool) {
	if top := len(seen) - 1; top >= 0 && seen[top] != nil {
		expectKey[top] = true
	}
}

func TestTheManagedSettingsOnlyTightenAndHoldNothingElse(t *testing.T) {
	t.Parallel()

	raw := fileText(t, filepath.Join(launcherDir(t), managedSettingsFile))

	for _, problem := range managedProblems(raw) {
		t.Errorf("%s: %s", managedSettingsFile, problem)
	}
}

// The allowlist is only worth anything if it refuses what it is for: each of these loosens a seat,
// or adds something nobody argued for, and must be reported.
func TestTheManagedSettingsAllowlistRefusesWhatLoosens(t *testing.T) {
	t.Parallel()

	const base = `"deny":["AskUserQuestion","EnterPlanMode","ExitPlanMode"],"denyInsteadOfPrompting":true`

	const env = `"env":{"DISABLE_AUTOUPDATER":"1","CLAUDE_CODE_DISABLE_AGENT_VIEW":"1","CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY":"1"}`

	if got := managedProblems(`{"permissions":{` + base + `},` + env + `}`); len(got) != 0 {
		t.Fatalf("the allowed file is refused: %v", got)
	}

	for name, raw := range map[string]string{
		"an allow rule":      `{"permissions":{` + base + `,"allow":["Bash"]},` + env + `}`,
		"a permission mode":  `{"permissions":{` + base + `,"defaultMode":"bypassPermissions"},` + env + `}`,
		"the bypass key":     `{"permissions":{` + base + `},"skipDangerousModePermissionPrompt":true,` + env + `}`,
		"a missing deny":     `{"permissions":{"deny":["AskUserQuestion"],"denyInsteadOfPrompting":true},` + env + `}`,
		"an extra deny":      `{"permissions":{"deny":["AskUserQuestion","EnterPlanMode","ExitPlanMode","Bash"],"denyInsteadOfPrompting":true},` + env + `}`,
		"prompting back on":  `{"permissions":{"deny":["AskUserQuestion","EnterPlanMode","ExitPlanMode"],"denyInsteadOfPrompting":false},` + env + `}`,
		"another env switch": `{"permissions":{` + base + `},"env":{"DISABLE_AUTOUPDATER":"1","CLAUDE_CODE_DISABLE_AGENT_VIEW":"1","CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY":"1","ANTHROPIC_BASE_URL":"x"}}`,
		"not JSON":           `{`,
		// A parser that keeps the first of two equal keys reads a different file from one that
		// keeps the last, so a repeated key is refused whichever value is clean.
		"a repeated nested key":    `{"permissions":{"denyInsteadOfPrompting":false,` + base + `},` + env + `}`,
		"a repeated env switch":    `{"permissions":{` + base + `},"env":{"DISABLE_AUTOUPDATER":"0","DISABLE_AUTOUPDATER":"1","CLAUDE_CODE_DISABLE_AGENT_VIEW":"1","CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY":"1"}}`,
		"a repeated top-level key": `{"env":{},"permissions":{` + base + `},` + env + `}`,
	} {
		if len(managedProblems(raw)) == 0 {
			t.Errorf("%s is not reported", name)
		}
	}
}

func TestTheImageShipsTheManagedSettingsWhereClaudeCodeReadsThem(t *testing.T) {
	t.Parallel()

	final := finalStage(t, fileText(t, filepath.Join(launcherDir(t), "Dockerfile")))
	want := "COPY " + managedSettingsFile + " /etc/claude-code/managed-settings.json"

	if !strings.Contains(final, want) {
		t.Errorf("the image's last stage does not hold the line %q", want)
	}
}

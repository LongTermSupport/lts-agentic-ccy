package difftest

import (
	"strings"
	"testing"
)

// The launcher's safety case rests on a rootless engine, and the engine is the authority on that
// (issue 135). A scenario whose engine reports itself rootful, or cannot answer, must end with
// the engine having been handed nothing that runs or changes something: its recorded call list
// holds no such verb, whatever launcher path the scenario takes (--help, flag validation, a token
// flow, a launch). A scenario added for any path with such an engine is held to it without being
// named here.

// postureRule is a rule answering the engine's posture question.
func postureRule(r rule) bool {
	return len(r.Args) >= 3 && r.Args[0] == "info" &&
		(strings.Contains(r.Args[2], "Security.Rootless") || strings.Contains(r.Args[2], "SecurityOptions"))
}

// notRootless is a posture answer that is not a rootless engine's: a failure, an empty answer,
// podman's false, a docker whose security options do not name rootless.
func notRootless(r rule) bool {
	switch {
	case r.Exit != 0:
		return true
	case strings.Contains(r.Args[2], "Security.Rootless"):
		return strings.TrimSpace(r.Stdout) != "true"
	default:
		return !strings.Contains(r.Stdout, "name=rootless")
	}
}

// refusedPosture is whether the scenario's engine is told to be rootful or unreadable.
func refusedPosture(sc scenario) bool {
	for _, r := range sc.Rules {
		if postureRule(r) && notRootless(r) {
			return true
		}
	}

	return false
}

// readOnlyEngineCall is an engine call that cannot run or change anything: the posture question
// itself and the inspection verbs.
func readOnlyEngineCall(args []string) bool {
	switch args[0] {
	case "info", "version", "ps", "inspect", "stats":
		return true
	case "image", "container", "network":
		return len(args) > 1 && (args[1] == "inspect" || args[1] == "ls")
	}

	return false
}

// engineCallsBeyondRead is every call of a recorded call list that hands podman or docker a
// verb that runs or changes something.
func engineCallsBeyondRead(calls string) []string {
	var out []string

	for _, line := range strings.Split(calls, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || (fields[0] != "podman" && fields[0] != "docker") {
			continue
		}

		if !readOnlyEngineCall(fields[1:]) {
			out = append(out, line)
		}
	}

	return out
}

// section is the text of a golden between its "=== name" line and the next "=== " line.
func section(golden, name string) string {
	marker := "=== " + name + "\n"

	start := strings.Index(golden, marker)
	if start < 0 {
		return ""
	}

	rest := golden[start+len(marker):]
	if end := strings.Index(rest, "\n=== "); end >= 0 {
		return rest[:end]
	}

	return rest
}

func TestEngineCallsBeyondReadNamesOnlyTheVerbsThatRunOrChange(t *testing.T) {
	calls := "getenforce\npodman info --format x\npodman image inspect img\npodman run --rm img\n    env: X\ndocker build .\npodman network ls\ndocker rm c\nnerdctl run img"

	got := engineCallsBeyondRead(calls)
	if len(got) != 3 || got[0] != "podman run --rm img" || got[1] != "docker build ." || got[2] != "docker rm c" {
		t.Fatalf("got %v", got)
	}
}

func TestRefusedPostureIsAnEngineThatIsNotRootless(t *testing.T) {
	podman := []string{"info", "--format", "{{.Host.Security.Rootless}}"}
	docker := []string{"info", "--format", "{{.SecurityOptions}}"}

	cases := []struct {
		name string
		r    rule
		want bool
	}{
		{"podman false", rule{Tool: "podman", Args: podman, Stdout: "false\n"}, true},
		{"podman true", rule{Tool: "podman", Args: podman, Stdout: "true\n"}, false},
		{"podman fails", rule{Tool: "podman", Args: podman, Stderr: "no socket", Exit: 125}, true},
		{"podman silent", rule{Tool: "podman", Args: podman}, true},
		{"docker rootful", rule{Tool: "docker", Args: docker, Stdout: "[name=seccomp]\n"}, true},
		{"docker rootless", rule{Tool: "docker", Args: docker, Stdout: "[name=seccomp name=rootless]\n"}, false},
	}

	for _, tc := range cases {
		if got := refusedPosture(scenario{Rules: []rule{tc.r}}); got != tc.want {
			t.Errorf("%s: refused %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestAScenarioWithARefusedPostureRanNothingOnTheEngine(t *testing.T) {
	refused := 0

	for _, sc := range loadMatrix(t).Scenarios {
		if !refusedPosture(sc) {
			continue
		}

		refused++

		golden := readFile(t, goldenPath(sc.Name))
		if ran := engineCallsBeyondRead(section(golden, "calls")); len(ran) != 0 {
			t.Errorf("%s: the engine was rootful or unreadable, yet the launcher had run %v", sc.Name, ran)
		}
	}

	if refused < 6 {
		t.Fatalf("only %d scenarios give the engine a refused posture: the scan is looking for the wrong rule", refused)
	}
}

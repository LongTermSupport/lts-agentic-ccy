package ccylaunch

import (
	"path/filepath"
	"testing"
)

// selinuxVerdictOf is selinux_enforcing_verdict of a host's getenforce answer and an engine's label
// report as the launcher runs it. The decision is a pure function of the two raw answers, so every
// combination can be driven here, including the ones a developer machine never produces. The
// library is read here as well, so the test cache sees it as an input: bash is a program the cache
// cannot follow, and a change to the library must not replay a stale pass.
func selinuxVerdictOf(t *testing.T, enforce, report string) bashResult {
	t.Helper()

	lib := filepath.Join(launcherDir(t), "lib", "common-pure.bash")

	if fileText(t, lib) == "" {
		t.Fatalf("%s is empty", lib)
	}

	return runBash(t, "source \"$1\" || exit 90\nselinux_enforcing_verdict \"$2\" \"$3\"\n", lib, enforce, report)
}

// On an SELinux-enforcing host a container cannot read the project it was handed unless the mounts
// are relabelled, so the verdict decides whether they carry a relabel: enforcing and permissive hosts
// whose engine labels get one, a host or engine that does not label gets none.
// Ports scripts/test-ccy-selinux-verdict.bash of fedora-desktop.
func TestTheVerdictFollowsTheHostAndTheEnginesLabelling(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ enforce, report, want string }{
		"enforcing host, engine labelling":                 {"Enforcing", "true", "enforcing"},
		"trailing newline on the engine report":            {"Enforcing", "true\n", "enforcing"},
		"surrounding whitespace on both answers":           {" Enforcing ", " true ", "enforcing"},
		"enforcing host, engine not labelling":             {"Enforcing", "false", "off"},
		"permissive host, engine labelling":                {"Permissive", "true", "permissive"},
		"permissive host, engine not labelling":            {"Permissive", "false", "off"},
		"disabled host":                                    {"Disabled", "true", "off"},
		"disabled host, engine not labelling":              {"Disabled", "false", "off"},
		"no SELinux userland and the engine agrees":        {"", "false", "off"},
		"disabled host whatever the engine report says":    {"Disabled", "", "off"},
		"disabled host with an engine error as the report": {"Disabled", "Error: cannot connect", "off"},
	} {
		res := selinuxVerdictOf(t, tc.enforce, tc.report)

		if res.code != 0 || res.stdout != tc.want+"\n" {
			t.Errorf("%s: got %q (exit %d, %q), want %q", name, res.stdout, res.code, res.stderr, tc.want)
		}
	}
}

// Unknown is a verdict, not a skip: the launcher relabels when it cannot say, because a mount that
// was not relabelled on an enforcing host is silently unreadable. Silence, an engine's error text,
// shell error text in place of getenforce's answer, and a spelling getenforce does not use are never
// read as off.
func TestAnAnswerThatCannotBeReadIsUnknownNeverOff(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ enforce, report string }{
		"permissive host, engine report empty":          {"Permissive", ""},
		"no getenforce but the engine claims labelling": {"", "true"},
		"nothing readable from either":                  {"", ""},
		"enforcing host, engine report empty":           {"Enforcing", ""},
		"enforcing host, engine error text":             {"Enforcing", "Error: cannot connect"},
		"shell error text where getenforce answers":     {"getenforce: command not found", "true"},
		"lower-case is not getenforce's spelling":       {"enforcing", "true"},
		"permissive host, engine error text":            {"Permissive", "Error: cannot connect"},
	} {
		res := selinuxVerdictOf(t, tc.enforce, tc.report)

		if res.code != 0 || res.stdout != "unknown\n" {
			t.Errorf("%s: got %q (exit %d, %q), want unknown", name, res.stdout, res.code, res.stderr)
		}
	}
}

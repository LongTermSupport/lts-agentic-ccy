package ccylaunch

import (
	"path/filepath"
	"testing"
)

// rootlessVerdictOf is engine_rootless_verdict of an engine's raw report as the launcher runs it.
// The decision takes the report as a string, so a rootful engine can be simulated without one. The
// library is read here as well, so the test cache sees it as an input: bash is a program the cache
// cannot follow, and a change to the library must not replay a stale pass.
func rootlessVerdictOf(t *testing.T, engine, report string) bashResult {
	t.Helper()

	lib := filepath.Join(launcherDir(t), "lib", "common-pure.bash")

	if fileText(t, lib) == "" {
		t.Fatalf("%s is empty", lib)
	}

	return runBash(t, "source \"$1\" || exit 90\nengine_rootless_verdict \"$2\" \"$3\"\n", lib, engine, report)
}

// A root container engine hands an agent the host, so the launcher refuses one. The verdict is
// rootless only when the engine says so.
// Ports scripts/test-ccy-rootless-guard.bash of fedora-desktop.
func TestAnEngineIsJudgedRootlessOrRootfulFromItsOwnReport(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ engine, report, want string }{
		"podman rootless daemon":            {"podman", "true", "rootless"},
		"podman trailing newline":           {"podman", "true\n", "rootless"},
		"podman surrounding spaces":         {"podman", "  true ", "rootless"},
		"podman rootful daemon":             {"podman", "false", "rootful"},
		"docker rootless daemon":            {"docker", "[name=rootless name=seccomp,profile=builtin name=cgroupns]", "rootless"},
		"docker rootful daemon":             {"docker", "[name=seccomp,profile=builtin name=cgroupns]", "rootful"},
		"docker rootless is not the first":  {"docker", "[name=seccomp,profile=builtin name=rootless]", "rootless"},
		"podman rootful with trailing line": {"podman", "false\n", "rootful"},
	} {
		res := rootlessVerdictOf(t, tc.engine, tc.report)

		if res.code != 0 || res.stdout != tc.want+"\n" {
			t.Errorf("%s: got %q (exit %d, %q), want %q", name, res.stdout, res.code, res.stderr, tc.want)
		}
	}
}

// Silence is not safety. Asking an engine for a label that is absent can exit 0 with no output, so a
// guard that read silence as rootless would pass exactly when it could see least: anything the
// function cannot read is unknown, which the launcher refuses.
func TestAReportThatCannotBeReadIsUnknownNeverRootless(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct{ engine, report string }{
		"empty output":                 {"podman", ""},
		"whitespace only":              {"podman", "  \n\t "},
		"the engine's error text":      {"podman", "Error: unable to connect to Podman socket"},
		"a moved field":                {"podman", "<no value>"},
		"an unparseable value":         {"podman", "maybe"},
		"docker daemon unreachable":    {"docker", "Cannot connect to the Docker daemon."},
		"docker empty":                 {"docker", ""},
		"an engine ccy was not taught": {"nerdctl", "true"},
		"an engine named in no case":   {"", "true"},
	} {
		res := rootlessVerdictOf(t, tc.engine, tc.report)

		if res.code != 0 || res.stdout != "unknown\n" {
			t.Errorf("%s: got %q (exit %d, %q), want unknown", name, res.stdout, res.code, res.stderr)
		}
	}
}

// A control that fires is not one that discriminates: a function answering unknown for everything
// would pass every refusal above. The two verdicts the launcher acts on must be reachable and differ.
func TestTheRootlessAndRootfulVerdictsAreDistinct(t *testing.T) {
	t.Parallel()

	rootless := rootlessVerdictOf(t, "podman", "true")
	rootful := rootlessVerdictOf(t, "podman", "false")

	if rootless.stdout == rootful.stdout {
		t.Errorf("true and false give the same verdict %q: the function does not discriminate", rootless.stdout)
	}
}

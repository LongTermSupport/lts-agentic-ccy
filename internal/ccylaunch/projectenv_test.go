package ccylaunch

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

// projectEnvResult is what the step printed, the workspace's path replaced by WS, and what the
// probe wrote.
type projectEnvResult struct {
	stdout, probed string
}

// projectEnvRun is the entrypoint's own project env step, cut out of the real file and pointed at a
// throwaway workspace in place of /workspace, run with the files given (name under .claude/ccy to
// content) and then probe, which prints what the session would see to the file it is given as $1.
// preamble runs before the step, as the launcher's environment would have.
func projectEnvRun(t *testing.T, files map[string]string, preamble, probe string) projectEnvResult {
	t.Helper()

	entrypoint := fileText(t, filepath.Join(launcherDir(t), "entrypoint.sh"))
	block := between(t, entrypoint, "# >>> PROJECT-ENV\n", "# <<< PROJECT-ENV\n")

	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".claude", "ccy"), 0o750); err != nil {
		t.Fatal(err)
	}

	for name, content := range files {
		if folder, isFolder := strings.CutSuffix(name, "/"); isFolder {
			if err := os.Mkdir(filepath.Join(ws, ".claude", "ccy", folder), 0o750); err != nil {
				t.Fatal(err)
			}

			continue
		}

		if err := rootfs.WriteFile(filepath.Join(ws, ".claude", "ccy", name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	out := filepath.Join(t.TempDir(), "probed")
	// The test's own TEAMCHAT_ variables must not reach the step: the launcher's are the preamble's.
	script := "for _v in \"${!TEAMCHAT_@}\"; do unset \"$_v\"; done\n" + preamble + "\n" +
		strings.ReplaceAll(block, "/workspace", ws) + "\n" + probe + "\n"

	got := runBash(t, script, out)
	if got.code != 0 {
		t.Fatalf("the PROJECT-ENV block failed (%d): %q", got.code, got.stderr)
	}

	raw, err := rootfs.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	return projectEnvResult{stdout: strings.ReplaceAll(got.stdout, ws, "WS"), probed: string(raw)}
}

const probeABC = `printf '%s|%s|%s' "${A:-}" "${B:-}" "${C:-}" >"$1"`

// ccy.env is tracked and shared by every clone; ccy.env.local is the untracked per-checkout file
// sourced after it, so its values win and it sees the first one's.
func TestTheProjectEnvStepSourcesCcyEnvThenCcyEnvLocalSoTheLocalFileWins(t *testing.T) {
	t.Parallel()

	const shared = "export A=project\nexport B=\"${B:-project}\"\n"

	for name, tc := range map[string]struct {
		files map[string]string
		want  string
	}{
		"neither file: nothing is set": {nil, "||"},
		"ccy.env only":                 {map[string]string{"ccy.env": shared}, "project|project|"},
		"ccy.env.local wins over ccy.env and adds its own": {
			map[string]string{"ccy.env": shared, "ccy.env.local": "export B=local\nexport C=local\n"},
			"project|local|local",
		},
		"ccy.env.local without ccy.env": {
			map[string]string{"ccy.env.local": "export B=local\nexport C=local\n"}, "|local|local",
		},
		"ccy.env.local sees ccy.env's values": {
			map[string]string{"ccy.env": "export A=project\n", "ccy.env.local": "export A=\"$A-then-local\"\n"},
			"project-then-local||",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := projectEnvRun(t, tc.files, "", probeABC)
			if got.probed != tc.want {
				t.Fatalf("the session sees %q, want %q", got.probed, tc.want)
			}
		})
	}
}

// The step is sourced at the top level, so a declare in the project's file stays global, as an
// export does.
func TestADeclareInCcyEnvLocalStaysGlobal(t *testing.T) {
	t.Parallel()

	got := projectEnvRun(t, map[string]string{"ccy.env.local": "declare -x D=declared\n"}, "", `printf '%s' "${D:-}" >"$1"`)
	if got.probed != "declared" {
		t.Fatalf("D is %q after a declare in ccy.env.local", got.probed)
	}
}

// Each file that exists is announced as it is sourced, ccy.env first; a missing one is neither
// announced nor sourced.
func TestTheProjectEnvStepAnnouncesEachFileItSourcesInTheOrderItSourcesThem(t *testing.T) {
	t.Parallel()

	const (
		shared = "Sourcing project ccy env: WS/.claude/ccy/ccy.env\n"
		local  = "Sourcing project ccy env: WS/.claude/ccy/ccy.env.local\n"
	)

	for name, tc := range map[string]struct {
		files map[string]string
		want  string
	}{
		"neither":               {nil, ""},
		"ccy.env only":          {map[string]string{"ccy.env": ":\n"}, shared},
		"ccy.env.local only":    {map[string]string{"ccy.env.local": ":\n"}, local},
		"a folder of that name": {map[string]string{"ccy.env.local/": ""}, ""},
		"both, ccy.env first": {
			map[string]string{"ccy.env.local": ":\n", "ccy.env": ":\n"}, shared + local,
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := projectEnvRun(t, tc.files, "", `: >"$1"`)
			if got.stdout != tc.want {
				t.Fatalf("announced %q, want %q", got.stdout, tc.want)
			}
		})
	}
}

// A project file may set, change or unset a TEAMCHAT_ variable, and the agent-bus step after it
// refuses a launch in which one did: the step takes its snapshot of them before it sources either.
func TestTheProjectEnvStepSnapshotsTheTeamchatVariablesBeforeSourcingAnyFile(t *testing.T) {
	t.Parallel()

	got := projectEnvRun(t,
		map[string]string{"ccy.env": "export TEAMCHAT_K=changed\nexport TEAMCHAT_NEW=added\n"},
		"export TEAMCHAT_K='launcher value' TEAMCHAT_OTHER=second",
		`printf '%s' "$_ccy_bus_before" >"$1"`)

	if got.probed != "TEAMCHAT_K=launcher\\ value\nTEAMCHAT_OTHER=second" {
		t.Fatalf("the snapshot is %q, want the launcher's two variables alone, as they were passed", got.probed)
	}
}

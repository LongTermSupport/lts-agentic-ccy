package ccylaunch

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/modroot"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// A scriptable ccy is the same container launch as an interactive one (issue 138, the owner's
// direction): these tests hold the CI path to the launcher's own run, so a flag the launcher
// gains later is in the CI path or in ciDifferences, never missing without anyone having said so.

var (
	envOnRun   = regexp.MustCompile(`-e "?([A-Z][A-Z0-9_]*)`)
	labelOnRun = regexp.MustCompile(`--label "?([a-z][a-z-]*)`)
	destOnMnt  = regexp.MustCompile(`:(/[A-Za-z0-9_./-]+)`)
)

func launcherText(t *testing.T) string {
	t.Helper()

	b, err := os.ReadFile(filepath.Join(modroot.Dir(t), "files", "var", "local", "claude-yolo", "claude-yolo"))
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

// launcherSpan is the text from the first start to the next end after it.
func launcherSpan(t *testing.T, text, start, end string) string {
	t.Helper()

	_, rest, ok := strings.Cut(text, start)
	if !ok {
		t.Fatalf("the launcher has no %q any more: this test must follow it", start)
	}

	body, _, ok := strings.Cut(rest, end)
	if !ok {
		t.Fatalf("the launcher has no %q after %q: this test must follow it", end, start)
	}

	return body
}

// interactiveRun is what the launcher's own run carries: kind:name keys.
func interactiveRun(t *testing.T) map[string]bool {
	t.Helper()

	text := launcherText(t)
	run := launcherSpan(t, text, "ccy_agent_container run", `"${CCY_AGENT_CMD[@]}"`)
	mounts := launcherSpan(t, text, "DOCKER_MOUNTS=(", "\n)")
	got := map[string]bool{}

	for _, m := range envOnRun.FindAllStringSubmatch(run, -1) {
		got[kindEnv+":"+m[1]] = true
	}

	for _, m := range labelOnRun.FindAllStringSubmatch(run, -1) {
		got[kindLabel+":"+m[1]] = true
	}

	for _, m := range destOnMnt.FindAllStringSubmatch(mounts, -1) {
		got[kindMount+":"+m[1]] = true
	}

	return got
}

// nameOf is the part of an -e or --label value before its '='.
func nameOf(v string) string { return strings.SplitN(v, "=", 2)[0] }

// jobCarries is the same keys, read off the argv the CI path hands the engine.
func jobCarries(args []string) map[string]bool {
	got := map[string]bool{}

	for i := 0; i+1 < len(args); i++ {
		next := args[i+1]

		switch args[i] {
		case "-e":
			got[kindEnv+":"+nameOf(next)] = true
		case "--label":
			got[kindLabel+":"+nameOf(next)] = true
		case "-v":
			if m := destOnMnt.FindStringSubmatch(next); m != nil {
				got[kindMount+":"+m[1]] = true
			}
		}
	}

	return got
}

// passes runs the job and fails the test unless it exits 0.
func passes(t *testing.T, r *run) {
	t.Helper()

	if code := r.start(t); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, r.stderr)
	}
}

func withProjectDockerfile(t *testing.T, r *run) {
	t.Helper()

	dockerfile := filepath.Join(r.front.Dir, ".claude", "ccy", "Dockerfile")
	if err := os.MkdirAll(filepath.Dir(dockerfile), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(dockerfile, []byte("FROM claude-yolo:latest\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func projectNameOf(t *testing.T, r *run) string {
	t.Helper()

	dir, err := filepath.Abs(r.front.Dir)
	if err != nil {
		t.Fatal(err)
	}

	return registry.ProjectName(dir)
}

func TestACIJobCarriesWhatAnInteractiveLaunchCarriesOrNamesWhyNot(t *testing.T) {
	t.Parallel()

	r := ciRun(t, "--prompt", "hi")
	r.env(ghTokenEnv + "=gh-placeholder")
	passes(t, r)

	carried := jobCarries(jobCall(t, r).Args)
	interactive := interactiveRun(t)
	launcher := launcherText(t)
	named := map[string]bool{}

	for _, d := range ciDifferences {
		key := d.Kind + ":" + d.Name
		named[key] = true

		switch {
		case d.Reason == "":
			t.Errorf("%s is a difference with no reason", key)
		case d.Kind == kindBind && !strings.Contains(launcher, d.Name):
			t.Errorf("%s: the launcher no longer has it, so the difference is stale", key)
		case d.Kind != kindBind && !interactive[key]:
			t.Errorf("%s: the launcher's run no longer has it, so the difference is stale", key)
		case carried[key]:
			t.Errorf("%s: the CI path has it, so it is not a difference", key)
		}
	}

	var missing []string

	for key := range interactive {
		if !carried[key] && !named[key] {
			missing = append(missing, key)
		}
	}

	sort.Strings(missing)

	if len(missing) > 0 {
		t.Errorf("the interactive run has these and the CI path neither carries nor names them in ciDifferences: %v", missing)
	}
}

func TestEveryDifferenceIsNamedInTheCIRunnerDoc(t *testing.T) {
	t.Parallel()

	b, err := os.ReadFile(filepath.Join(modroot.Dir(t), "docs", "ci-runner.md"))
	if err != nil {
		t.Fatal(err)
	}

	doc := string(b)

	for _, d := range ciDifferences {
		if !strings.Contains(doc, "`"+d.Name+"`") {
			t.Errorf("docs/ci-runner.md does not name the difference `%s` (%s)", d.Name, d.Reason)
		}
	}
}

func TestACIJobLabelsItsProjectAsAnInteractiveLaunchDoes(t *testing.T) {
	t.Parallel()

	r := ciRun(t, "--prompt", "hi")
	passes(t, r)

	if want := "ccy-project=" + projectNameOf(t, r); !slices.Contains(jobCall(t, r).Args, want) {
		t.Errorf("no %s label: %v", want, jobCall(t, r).Args)
	}
}

func TestACIJobSetsTheIdentityLabelsEmpty(t *testing.T) {
	t.Parallel()

	r := ciRun(t, "--prompt", "hi")
	passes(t, r)

	args := jobCall(t, r).Args
	for _, want := range []string{"ccy-github=", "ccy-token=", "ccy-ssh-keys="} {
		if !slices.Contains(args, want) {
			t.Errorf("no empty label %s: %v", want, args)
		}
	}
}

func TestACheckoutWithAProjectDockerfileRunsInItsProjectImage(t *testing.T) {
	t.Parallel()

	r := ciRun(t, "--prompt", "hi")
	withProjectDockerfile(t, r)
	passes(t, r)

	if want := "claude-yolo:" + projectNameOf(t, r); !slices.Contains(jobCall(t, r).Args, want) {
		t.Errorf("the job did not run in %s: %v", want, jobCall(t, r).Args)
	}
}

// A project Dockerfile the job cannot look at is not a project without one (issue 212): a link
// that points at itself above it makes the look fail, and the job stops naming the path rather
// than running in the stock image.
func TestACheckoutWhoseProjectDockerfileCannotBeLookedAtFailsNamingIt(t *testing.T) {
	t.Parallel()

	r := ciRun(t, "--prompt", "hi")
	r.link(t, ".claude/ccy", "ccy")

	if code := r.start(t); code == term.ExitOK {
		t.Fatalf("the job ran though its project Dockerfile could not be looked at")
	}

	if want := filepath.Join(r.front.Dir, ".claude", "ccy", "Dockerfile"); !strings.Contains(r.stderr.String(), want) {
		t.Errorf("stderr does not name %s: %q", want, r.stderr)
	}

	for _, c := range beyondPosture(r.runner) {
		if isJob(c) {
			t.Fatalf("the job reached the engine: %v", c.Args)
		}
	}
}

// A plain file where .claude should be is a checkout with no project Dockerfile, as an absent
// one is: the image choice does not refuse it (a later look at the checkout's other files may).
func TestACheckoutWhoseDotClaudeIsAPlainFileHasNoProjectDockerfile(t *testing.T) {
	t.Parallel()

	r := ciRun(t, "--prompt", "hi")
	r.write(t, ".claude", "not a directory\n")
	r.start(t)

	if strings.Contains(r.stderr.String(), "cannot look at the project Dockerfile") {
		t.Errorf("the image choice refused a checkout with no project Dockerfile: %q", r.stderr)
	}
}

// An MCP config the job cannot look at is refused with the reason the look gave, not as a file
// that is merely missing.
func TestAnMCPConfigThatCannotBeLookedAtIsRefusedWithTheReason(t *testing.T) {
	t.Parallel()

	loop := filepath.Join(t.TempDir(), "mcp.json")
	if err := os.Symlink("mcp.json", loop); err != nil {
		t.Fatal(err)
	}

	r := ciRun(t, "--prompt", "hi")
	r.env(ciMCPEnv + "=" + loop)

	if code := r.start(t); code == term.ExitOK {
		t.Fatalf("the job ran with an MCP config it could not look at")
	}

	if !strings.Contains(r.stderr.String(), loop) || !strings.Contains(r.stderr.String(), "too many levels of symbolic links") {
		t.Errorf("stderr does not name %s with the reason: %q", loop, r.stderr)
	}
}

func TestANamedImageOverridesTheProjectImage(t *testing.T) {
	t.Parallel()

	r := ciRun(t, "--prompt", "hi")
	r.env(ciImageEnv + "=registry-A/image-B:1")
	withProjectDockerfile(t, r)
	passes(t, r)

	if !slices.Contains(jobCall(t, r).Args, "registry-A/image-B:1") {
		t.Errorf("the named image was not used: %v", jobCall(t, r).Args)
	}
}

func TestACIJobOnAnEngineThatIsNotRootlessRunsNothing(t *testing.T) {
	t.Parallel()

	r := ciRun(t, "--prompt", "hi")
	r.runner.On([]string{"podman", "info", "--format", "{{.Host.Security.Rootless}}"}, execx.Result{Stdout: []byte("false\n")})

	if code := r.start(t); code == term.ExitOK {
		t.Fatalf("a job ran on an engine that is not rootless")
	}

	for _, c := range beyondPosture(r.runner) {
		if isJob(c) {
			t.Fatalf("the job reached the engine: %v", c.Args)
		}
	}
}

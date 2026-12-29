package ccylaunch

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

var helpWithFlg = "Usage: claude\n  --" + "disallowedTools <tools...>  Deny\n"

// ciRun is a CI job's run: the checkout in its own directory (front.Dir), the declared inputs of
// a class-A job, a claude whose help has the flag, and a container that exits 0.
func ciRun(t *testing.T, args ...string) *run {
	t.Helper()

	r := newRun(install(t), args...)
	r.front.Dir = t.TempDir()
	r.env(ciEnv+"=1", ciClassEnv+"=A", checkEnvName+"="+checkValue)
	r.runner.On([]string{"podman", "image", "inspect"}, execx.Result{Stdout: []byte("sha256:abc\n")})
	r.runner.On([]string{"getenforce"}, execx.Result{Stdout: []byte("Enforcing\n")})
	r.runner.On([]string{"podman", "info", "--format", "{{.Host.Security.SELinuxEnabled}}"}, execx.Result{Stdout: []byte("true\n")})
	r.job(0, helpWithFlg)

	return r
}

// set gives a variable a new value: the first entry of a name is the one a program reads, so
// the old one goes.
func (r *run) set(name, value string) {
	r.front.Environ = slices.DeleteFunc(r.front.Environ, func(kv string) bool { return strings.HasPrefix(kv, name+"=") })
	r.env(name + "=" + value)
}

// job makes the claude --help answer help and the job's container exit with code.
func (r *run) job(code int, help string) {
	r.runner.OnFunc([]string{"podman", "run"}, func(c execx.Cmd) (execx.Result, error) {
		if slices.Contains(c.Args, "--help") {
			return execx.Result{Stdout: []byte(help)}, nil
		}

		return execx.Result{ExitCode: code}, nil
	})
}

func isJob(c execx.Cmd) bool {
	return len(c.Args) > 0 && c.Args[0] == "run" && !slices.Contains(c.Args, "--help")
}

// jobCall is the container run of the job itself.
func jobCall(t *testing.T, r *run) execx.Cmd {
	t.Helper()

	for _, c := range beyondPosture(r.runner) {
		if isJob(c) {
			return c
		}
	}

	t.Fatalf("no job was run: %v", r.runner.Calls())

	return execx.Cmd{}
}

func ciFails(t *testing.T, r *run, want term.ExitCode, words ...string) {
	t.Helper()

	if code := r.start(t); code != want {
		t.Fatalf("exit %d, want %d; stderr %q", code, want, r.stderr)
	}

	for _, w := range words {
		if !strings.Contains(r.stderr.String(), w) {
			t.Fatalf("stderr %q does not say %q", r.stderr, w)
		}
	}

	if want == term.ExitOK {
		return
	}

	for _, c := range beyondPosture(r.runner) {
		if isJob(c) {
			t.Fatalf("a job ran after a refusal: %q", c.Args)
		}
	}
}

func TestACIJobRunsHeadlessWithTheFixedFlagSet(t *testing.T) {
	t.Parallel()

	r := ciRun(t, "--prompt", "review this", "--container-name", "job-A")
	r.env("GH_TOKEN=gh-placeholder")

	if code := r.start(t); code != term.ExitOK {
		t.Fatalf("exit %d, stderr %q", code, r.stderr)
	}

	c := jobCall(t, r)
	for _, bad := range []string{"-it", "--device", "-t"} {
		if slices.Contains(c.Args, bad) {
			t.Fatalf("the CI run has %s: %q", bad, c.Args)
		}
	}

	joined := " " + strings.Join(c.Args, " ") + " "
	for _, want := range []string{
		" -i ", " --name job-A ", " -v " + r.front.Dir + ":/workspace:z ", " -e " + checkEnvName + " ", " -e GH_TOKEN ", " -w /workspace ",
		" claude-yolo:latest claude --dangerously-skip-permissions -p review this --disallowedTools Edit,Write,NotebookEdit",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("the run lacks %q: %q", want, c.Args)
		}
	}

	if len(c.Secrets) != 2 || strings.Contains(joined, checkValue) || strings.Contains(joined, "gh-placeholder") {
		t.Fatalf("the tokens go by name only: secrets %v argv %q", c.Secrets, c.Args)
	}

	if entries, err := os.ReadDir(r.front.Dir); err != nil || len(entries) != 0 {
		t.Fatalf("the job checkout was written to: %v %v", entries, err)
	}
}

func TestTheContainersExitStatusIsCcysAndANamedContainerIsNeverRemoved(t *testing.T) {
	t.Parallel()

	r := ciRun(t, "--prompt", "p", "--container-name", "job-A")
	r.job(7, helpWithFlg)

	if code := r.start(t); code != 7 {
		t.Fatalf("exit %d, want the container's 7", code)
	}

	for _, c := range r.runner.Calls() {
		if len(c.Args) > 0 && (c.Args[0] == "rm" || c.Args[0] == "stop") {
			t.Fatalf("a caller's container was touched: %q", c.Args)
		}
	}
}

func TestClassBDeniesBash(t *testing.T) {
	t.Parallel()

	r := ciRun(t, "--prompt", "p")
	r.set(ciClassEnv, "B")
	ciFails(t, r, term.ExitOK)

	if args := jobCall(t, r).Args; !slices.Contains(args, "Bash,Edit,Write,NotebookEdit") {
		t.Fatalf("class B run %q", args)
	}
}

func TestEveryMissingInputIsNamedAndNothingRuns(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		mutate func(*run)
		code   term.ExitCode
		word   string
	}{
		"no prompt":     {func(r *run) { r.front.Args = nil }, term.ExitUsage, "--prompt"},
		"unknown arg":   {func(r *run) { r.front.Args = []string{"--prompt", "p", "-it"} }, term.ExitUsage, "-it"},
		"empty prompt":  {func(r *run) { r.front.Args = []string{"--prompt", ""} }, term.ExitUsage, "--prompt"},
		"no class":      {func(r *run) { r.set(ciClassEnv, "") }, term.ExitConfig, ciClassEnv},
		"bad class":     {func(r *run) { r.set(ciClassEnv, "Z") }, term.ExitConfig, "A, B"},
		"no token":      {func(r *run) { r.set(checkEnvName, "") }, term.ExitConfig, checkEnvName},
		"junk token":    {func(r *run) { r.set(checkEnvName, "a b") }, term.ExitConfig, "not a token"},
		"legacy":        {func(r *run) { r.env(LegacyEnv + "=1") }, term.ExitUsage, LegacyEnv},
		"missing mcp":   {func(r *run) { r.env(ciMCPEnv + "=/nonexistent/mcp.json") }, term.ExitConfig, ciMCPEnv},
		"relative mcp":  {func(r *run) { r.env(ciMCPEnv + "=mcp.json") }, term.ExitConfig, "absolute"},
		"no engine":     {func(r *run) { r.env("CCY_CONTAINER_ENGINE=nerdctl") }, term.ExitConfig, "CCY_CONTAINER_ENGINE"},
		"help lacks it": {func(r *run) { r.job(0, "Usage: claude\n") }, term.ExitConfig, disallowedFlag},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := ciRun(t, "--prompt", "p")
			tc.mutate(r)
			ciFails(t, r, tc.code, tc.word)
		})
	}
}

// A flag the path does not have is said to be unknown, wherever it stands: said to "need a value" it
// reads as a real flag that was left incomplete (found on a host run of `ccy --bogus`).
func TestAnUnknownFlagIsNeverSaidToNeedAValue(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"--bogus"}, {"--prompt", "p", "--bogus"}} {
		r := ciRun(t, "--prompt", "p")
		r.front.Args = args
		ciFails(t, r, term.ExitUsage, "--bogus", "is not an argument of the non-interactive path")

		if strings.Contains(r.stderr.String(), "needs a value") {
			t.Errorf("for %q the refusal says the flag needs a value: %s", args, r.stderr.String())
		}
	}
}

// The other direction: a flag the path has, left without its value, still says it needs one.
func TestAKnownFlagWithoutItsValueIsSaidToNeedOne(t *testing.T) {
	t.Parallel()

	cases := map[string][]string{
		"prompt last":         {"--prompt"},
		"container name last": {"--prompt", "p", "--container-name"},
		"empty prompt":        {"--prompt", ""},
		"empty name":          {"--prompt", "p", "--container-name", ""},
	}

	for name, args := range cases {
		t.Run(name, func(t *testing.T) {
			r := ciRun(t, "--prompt", "p")
			r.front.Args = args
			ciFails(t, r, term.ExitUsage, "needs a value")
		})
	}
}

func TestAMissingImageIsAConfigFailureNamingHowToBuildIt(t *testing.T) {
	t.Parallel()

	r := ciRun(t, "--prompt", "p")
	r.runner.On([]string{"podman", "image", "inspect"}, execx.Result{ExitCode: 125, Stderr: []byte("Error: no such image\n")})
	ciFails(t, r, term.ExitConfig, "claude-yolo:latest", "--rebuild")
}

func TestAnMCPConfigIsMountedReadOnlyAndStrict(t *testing.T) {
	t.Parallel()

	r := ciRun(t, "--prompt", "p")
	mcp := filepath.Join(t.TempDir(), "mcp.json")

	if err := os.WriteFile(mcp, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	r.env(ciMCPEnv + "=" + mcp)
	ciFails(t, r, term.ExitOK)

	joined := " " + strings.Join(jobCall(t, r).Args, " ") + " "
	for _, want := range []string{" -v " + mcp + ":" + ciMCPTarget + ":ro,z ", " --mcp-config " + ciMCPTarget + " --strict-mcp-config"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("the run lacks %q: %s", want, joined)
		}
	}
}

func TestTheObservedToolsAreAssertedAgainstTheDeclaredSet(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	observed, declared := filepath.Join(dir, "observed"), filepath.Join(dir, "declared")

	for path, text := range map[string]string{observed: "Bash\nRead\nPatch\n", declared: "Bash\nRead\n"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	ciFails(t, ciRun(t, "--assert-tools", observed, declared), term.ExitConfig, "Patch")

	if err := os.WriteFile(observed, []byte("Bash\nRead\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	ciFails(t, ciRun(t, "--assert-tools", observed, declared), term.ExitOK)
	ciFails(t, ciRun(t, "--assert-tools", filepath.Join(dir, "absent"), declared), term.ExitConfig, "absent")
}

func TestWithoutTheVariableTheBashLauncherIsStillHandedTheRun(t *testing.T) {
	t.Parallel()

	dir := install(t)
	r := newRun(dir, "--prompt", "p")
	r.start(t)
	r.handedOver(t, dir)
}

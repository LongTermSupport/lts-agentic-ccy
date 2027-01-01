package ccylaunch

// The non-interactive path (Plan 00009, issue 138), a CI job's way to run ccy.
//
//   - F29. CCY_NON_INTERACTIVE set to anything but empty or 0 sends the run down this path, read
//     once, in ownFlag, never by testing for a terminal. The bash launcher is not run: this path
//     asks nothing, so there is nothing of the desktop's prompts to guard.
//   - F30. `--prompt TEXT [--container-name NAME]` is the whole command line; any other argument is
//     exit 64 naming it. Every other input is declared in the environment and a missing or
//     wrong one is exit 78 naming it: CCY_CI_CLASS (the job class, toolsurface.go),
//     CLAUDE_CODE_OAUTH_TOKEN (the caller's, a token's scopes are never ccy's to choose), GH_TOKEN
//     (optional, passed through as given), CCY_CI_IMAGE (optional, F34), CCY_CI_MCP_CONFIG
//     (optional, an absolute file). CCY_LEGACY with it is exit 64: there is no non-interactive
//     bash path. 64 and 78 exist only here.
//   - F31. The run is the interactive launch's own container run, less what a job has no use for
//     (ci_differences.go names each, and a test holds the two to each other): `-i` (never a
//     terminal), no device, no GUI or SSH mount, no internet preflight, the checkout at /workspace
//     read-write as an interactive launch mounts it, the tokens by name (never in argv), a
//     caller's container name used and never removed. The image's entrypoint runs as it does
//     interactively, so it sources the checkout's own ccy.env and ccy.env.local and links
//     /root/.claude to /workspace/.claude/ccy; ccy itself writes no file into the checkout.
//     The engine must report itself rootless (engine.RunJob), or nothing runs.
//   - F34. The image is the one an interactive launch of the checkout would pick: CCY_CI_IMAGE,
//     else claude-yolo:<project> when the checkout has a .claude/ccy/Dockerfile, else
//     claude-yolo:latest. It must exist: this path never builds.
//   - F32. The container's exit status is ccy's own. An engine that cannot run it is exit 1.
//   - F33. Before the job runs, assertions 1 and 4 of the tool surface are made (toolsurface.go):
//     the image's claude still has --disallowedTools, and the class table is coherent.
//     `--assert-tools OBSERVED DECLARED` makes assertions 2 and 3 on a captured tool list (exit
//     78 on a difference), the engine untouched.
import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/ccylimits"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/engine"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/registry"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

const (
	ciEnv       = "CCY_NON_INTERACTIVE"
	ciClassEnv  = "CCY_CI_CLASS"
	ciImageEnv  = "CCY_CI_IMAGE"
	ciMCPEnv    = "CCY_CI_MCP_CONFIG"
	ciMCPTarget = "/run/ccy-ci/mcp.json"
	ghTokenEnv  = "GH_TOKEN"

	// skipPermissionsEnv lets claude run its skip-permissions mode as the container's root, as an
	// interactive launch does.
	skipPermissionsEnv = "CLAUDE_CODE_EVEN_MORE_DANGEROUSLY_SKIP_PERMISSIONS"

	promptFlag   = "--prompt"
	nameFlag     = "--container-name"
	assertFlag   = "--assert-tools"
	ciPromptHelp = "usage: " + ciEnv + "=1 " + ciClassEnv + "=A|B " + checkEnvName + "=TOKEN claude-yolo " + promptFlag + " TEXT [" + nameFlag + " NAME]"
)

// ciOn is F29.
func (f Front) ciOn() bool {
	v := f.getenv(ciEnv)
	return v != "" && v != "0"
}

// ciJob is the declared inputs of one run.
type ciJob struct {
	prompt, name string
	class        surface
	image, mcp   string
	token, gh    string
	network      string // the declared services' network, "" when none
}

// ci is the non-interactive run.
func (f Front) ci(ctx context.Context) term.ExitCode {
	if f.legacy() {
		return f.failWith(term.ExitUsage, "ccy: "+LegacyEnv+" and "+ciEnv+" together: the bash launcher has no non-interactive path, so there is nothing to hand over to")
	}

	if len(f.Args) > 0 && f.Args[0] == assertFlag {
		return f.assertTools()
	}

	job, code := f.ciInputs()
	if code != term.ExitOK {
		return code
	}

	kind, why := f.engine()
	if why != "" {
		return f.failWith(term.ExitConfig, "ccy: CCY_CONTAINER_ENGINE or PATH: "+why)
	}

	lim, why := f.limits()
	if why != "" {
		return f.failWith(term.ExitConfig, "ccy: the limits are refused: "+why)
	}

	eng, err := engine.New(kind, f.Runner)
	if err != nil {
		return f.fail("ccy: " + err.Error())
	}

	if code = f.ciPreflight(ctx, eng, job, lim); code != term.ExitOK {
		return code
	}

	svc, code := f.ciServices(ctx, eng)
	if code != term.ExitOK {
		return code
	}

	job.network = svc.network
	code = f.ciRun(ctx, eng, job, lim)
	f.teardown(ctx, svc)

	return code
}

// ciInputs reads and checks every declared input.
func (f Front) ciInputs() (ciJob, term.ExitCode) {
	var job ciJob

	code := f.ciArgs(&job)
	if code != term.ExitOK {
		return job, code
	}

	class := f.getenv(ciClassEnv)
	if class == "" {
		return job, f.failWith(term.ExitConfig, "ccy: "+ciClassEnv+" is not set: name the job class ("+classNames()+")")
	}

	var err error
	if job.class, err = surfaceOf(class); err != nil {
		return job, f.failWith(term.ExitConfig, "ccy: "+ciClassEnv+": "+err.Error())
	}

	if err = assertTable(job.class); err != nil {
		return job, f.failWith(term.ExitConfig, "ccy: the tool surface table is wrong: "+err.Error())
	}

	if job.token = f.getenv(checkEnvName); job.token == "" {
		return job, f.failWith(term.ExitConfig, "ccy: "+checkEnvName+" is not set: the caller supplies the token, ccy never chooses its scopes")
	}

	if !tokenGrammar.MatchString(job.token) {
		return job, f.failWith(term.ExitConfig, "ccy: "+checkEnvName+" is not a token: it holds a character no token has")
	}

	job.gh = f.getenv(ghTokenEnv)

	if job.image, err = f.ciImage(); err != nil {
		return job, f.failWith(term.ExitConfig, "ccy: "+err.Error())
	}

	if job.mcp = f.getenv(ciMCPEnv); job.mcp != "" {
		if !filepath.IsAbs(job.mcp) {
			return job, f.failWith(term.ExitConfig, "ccy: "+ciMCPEnv+" must be an absolute path, not "+job.mcp)
		}

		info, statErr := os.Stat(job.mcp)
		if statErr != nil {
			return job, f.failWith(term.ExitConfig, "ccy: "+ciMCPEnv+" names no readable file: "+job.mcp+": "+statErr.Error())
		}

		if !info.Mode().IsRegular() {
			return job, f.failWith(term.ExitConfig, "ccy: "+ciMCPEnv+" names no readable file: "+job.mcp)
		}
	}

	return job, term.ExitOK
}

// ciImage is the image a job runs in, the one an interactive launch of the same checkout would
// pick (F34): the one named in CCY_CI_IMAGE, else the checkout's project image when it has a
// .claude/ccy/Dockerfile, else the base image. A project image is built by `ccy --rebuild` on the
// runner; this path never builds.
func (f Front) ciImage() (string, error) {
	if image := f.getenv(ciImageEnv); image != "" {
		return image, nil
	}

	checkout, err := filepath.Abs(f.root())
	if err != nil {
		return "", fmt.Errorf("the checkout %q has no absolute path: %w", f.root(), err)
	}

	dockerfile := filepath.Join(checkout, ".claude", "ccy", "Dockerfile")

	_, err = os.Lstat(dockerfile)

	switch {
	case fsx.Absent(err):
		return imageName, nil
	case err != nil:
		return "", fmt.Errorf("cannot look at the project Dockerfile %s: %w", dockerfile, err)
	}

	return "claude-yolo:" + registry.ProjectName(checkout), nil
}

// ciArgs is F30's command line.
func (f Front) ciArgs(job *ciJob) term.ExitCode {
	args := f.Args
	for len(args) > 0 {
		if args[0] != promptFlag && args[0] != nameFlag {
			return f.failWith(term.ExitUsage, "ccy: "+args[0]+" is not an argument of the non-interactive path (nothing is asked here)\n"+ciPromptHelp)
		}

		if len(args) < 2 || args[1] == "" {
			return f.failWith(term.ExitUsage, "ccy: "+args[0]+" needs a value\n"+ciPromptHelp)
		}

		switch args[0] {
		case promptFlag:
			job.prompt = args[1]
		case nameFlag:
			job.name = args[1]
		}

		args = args[2:]
	}

	if job.prompt == "" {
		return f.failWith(term.ExitUsage, "ccy: "+promptFlag+" is required\n"+ciPromptHelp)
	}

	return term.ExitOK
}

// ciPreflight is everything checked before the job runs, each a refusal that runs nothing.
func (f Front) ciPreflight(ctx context.Context, eng engine.Engine, job ciJob, lim ccylimits.Limits) term.ExitCode {
	ok, err := eng.ImageExists(ctx, job.image)
	if err != nil {
		return f.fail("ccy: could not ask whether the image " + job.image + " exists: " + err.Error())
	}

	if !ok {
		return f.failWith(term.ExitConfig, "ccy: the image "+job.image+" is not built, and this path never builds one: run 'ccy --rebuild' on the runner first, or name an image in "+ciImageEnv)
	}

	help, err := eng.ClaudeHelp(ctx, job.image, lim)
	if err != nil {
		return f.fail("ccy: claude --help would not run in " + job.image + ": " + err.Error())
	}

	if err = assertFlagExists(help); err != nil {
		return f.failWith(term.ExitConfig, "ccy: "+err.Error())
	}

	return term.ExitOK
}

// ciRun runs the job: F31 and F32.
func (f Front) ciRun(ctx context.Context, eng engine.Engine, job ciJob, lim ccylimits.Limits) term.ExitCode {
	checkout, err := filepath.Abs(f.root())
	if err != nil {
		return f.fail("ccy: the checkout cannot be found: " + err.Error())
	}

	selinux, err := eng.SELinuxMode(ctx)
	if err != nil {
		return f.fail("ccy: could not tell whether SELinux confines the mount: " + err.Error())
	}

	relabel := selinux.Relabel()
	flags := []string{"-i"}

	if job.name != "" {
		flags = append(flags, "--name", job.name)
	}

	// A job chooses no identity, token or key by name. The labels are set empty because a label
	// the engine is not given is taken from the image.
	flags = append(flags, "--label", "ccy=true", "--label", "ccy-project="+registry.ProjectName(checkout),
		"--label", "ccy-github=", "--label", "ccy-token=", "--label", "ccy-ssh-keys=",
		"-v", bind(checkout, "/workspace", "", relabel), "-w", "/workspace", "-e", checkEnvName,
		"-e", skipPermissionsEnv+"=1")
	command := []string{"claude", "--dangerously-skip-permissions", "-p", job.prompt}
	command = append(command, job.class.Flag()...)

	secrets, err := ciSecrets(job)
	if err != nil {
		return f.fail("ccy: " + err.Error())
	}

	if job.gh != "" {
		flags = append(flags, "-e", ghTokenEnv)
	}

	if job.network != "" {
		flags = append(flags, "--network", job.network)
	}

	if job.mcp != "" {
		flags = append(flags, "-v", bind(job.mcp, ciMCPTarget, "ro", relabel))
		command = append(command, "--mcp-config", ciMCPTarget, "--strict-mcp-config")
	}

	code, err := eng.RunJob(ctx, lim, engine.Job{Secrets: secrets, Stdout: f.Stdout, Stderr: f.Stderr, Flags: flags, Image: job.image, Args: command})

	switch {
	case errors.Is(err, engine.ErrNoImage):
		return f.failWith(term.ExitConfig, "ccy: the image "+job.image+" is not built")
	case err != nil:
		return f.fail("ccy: the job could not be run: " + err.Error())
	}

	return term.ExitCode(code)
}

func bind(src, dst, opts, relabel string) string {
	var o []string
	if opts != "" {
		o = append(o, opts)
	}

	if relabel != "" {
		o = append(o, relabel)
	}

	if len(o) == 0 {
		return src + ":" + dst
	}

	return src + ":" + dst + ":" + strings.Join(o, ",")
}

func ciSecrets(job ciJob) ([]execx.Secret, error) {
	token, err := execx.NewSecret(checkEnvName, job.token)
	if err != nil {
		return nil, err
	}

	secrets := []execx.Secret{token}

	if job.gh != "" {
		gh, ghErr := execx.NewSecret(ghTokenEnv, job.gh)
		if ghErr != nil {
			return nil, ghErr
		}

		secrets = append(secrets, gh)
	}

	return secrets, nil
}

// assertTools is F33's --assert-tools OBSERVED DECLARED, the class from CCY_CI_CLASS.
func (f Front) assertTools() term.ExitCode {
	if len(f.Args) != 3 {
		return f.failWith(term.ExitUsage, "usage: "+ciEnv+"=1 "+ciClassEnv+"=A|B claude-yolo "+assertFlag+" OBSERVED DECLARED")
	}

	class, err := surfaceOf(f.getenv(ciClassEnv))
	if err != nil {
		return f.failWith(term.ExitConfig, "ccy: "+ciClassEnv+": "+err.Error())
	}

	observed, err := os.ReadFile(f.Args[1])
	if err != nil {
		return f.failWith(term.ExitConfig, "ccy: the observed tool list cannot be read: "+err.Error())
	}

	declared, err := os.ReadFile(f.Args[2])
	if err != nil {
		return f.failWith(term.ExitConfig, "ccy: the declared tool list cannot be read: "+err.Error())
	}

	if err = class.AssertObserved(parseToolNames(string(observed)), parseToolNames(string(declared))); err != nil {
		return f.failWith(term.ExitConfig, fmt.Sprintf("ccy: the tool surface is not the declared one:\n%v", err))
	}

	return term.ExitOK
}

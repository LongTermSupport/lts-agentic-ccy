package ccylaunch

// A non-interactive run is the same container launch as an interactive one: the same image
// entrypoint, the same /workspace mount, the same limits, the same rootless gate. Everything the
// interactive launcher adds to its `run` that this path does not is listed here with its reason,
// and docs/ci-runner.md names each. A test reads the launcher's run block, so a flag added there
// is either in the CI path or in this table, never silently missing from a scriptable run.

// ciDifference is one thing an interactive launch has and a CI job does not.
type ciDifference struct {
	// Kind is env, label or mount (found in the launcher's run block), or bind (a mount the
	// launcher assembles in a function or variable, Name being the text that names it there).
	Kind   string
	Name   string
	Reason string
}

const (
	kindEnv   = "env"
	kindLabel = "label"
	kindMount = "mount"
	kindBind  = "bind"

	noTerminal = "a CI job has no terminal and no operator: "
)

var ciDifferences = []ciDifference{
	{kindMount, "/tmp/claude-config-import", "the host's git config is the desktop's; a job commits as its checkout and token say"},
	{kindBind, "ccy_env_local_mount_args", "the install's own ccy.env.local is the desktop's; a job reads the checkout's, if it has one"},
	{kindBind, "load_project_mounts", "the project's extra binds are approved by a person; " + noTerminal + "none can be approved"},
	{kindBind, "CCY_EXTRA_MOUNTS", "a helper wrapper's debug mounts belong to the desktop"},
	{kindBind, "SSH_MOUNTS", "no SSH agent or key is forwarded: the token is the credential"},
	{kindBind, "GUI_MOUNTS", noTerminal + "no display"},
	{kindBind, "GPU_DEVICE_FLAGS", noTerminal + "no device"},
	{kindBind, "NETWORK_FLAG", "the network is the declared services' network (ci-network), never an interactive choice"},
	{kindLabel, "ccy-github", "no GitHub identity is chosen: GH_TOKEN is passed as given"},
	{kindLabel, "ccy-token", "no token is chosen by name: the caller supplies the token"},
	{kindLabel, "ccy-ssh-keys", "no SSH key is chosen"},
	{kindEnv, "GITHUB_USERNAME", "no GitHub identity is chosen"},
	{kindEnv, "DEBUG_MODE", noTerminal + "no debug session"},
	{kindEnv, "DEBUG_ENTRYPOINT", noTerminal + "no debug session"},
	{kindEnv, "SSH_KEY_PATHS", "no SSH key is forwarded"},
	{kindEnv, "SSH_AGENT_FORWARDED", "no SSH agent is forwarded"},
	{kindEnv, "SSH_CONFIG_EXTRA_B64", "no SSH key is forwarded"},
	{kindEnv, "SSH_KNOWN_HOSTS_PINS", "no SSH key is forwarded"},
	{kindEnv, "GITHUB_SSH_443", "no SSH key is forwarded"},
	{kindEnv, "CCY_HOST_HOSTNAME", "the desktop's hostname is not a job's"},
	{kindEnv, "TZ", "a job runs in the image's time zone, not the desktop's"},
	{kindEnv, "CCY_CLAUDE_WRAPPER", "the interactive supervisor's wrapper"},
	{kindEnv, "CCY_NO_SUPERVISOR", "the interactive supervisor's switch"},
	{kindEnv, "CCY_SESSION_TOKEN_NAME", "no token is chosen by name: the caller supplies the token"},
	{kindEnv, "CCY_LIFECYCLE_LAUNCH_ID", "a seat's lifecycle, which a job does not have"},
	{kindEnv, "CCY_LIFECYCLE_MAX_AGE_SECONDS", "a seat's lifecycle, which a job does not have"},
	{kindEnv, "CCY_LIFECYCLE_DEADLINE_EPOCH", "a seat's lifecycle, which a job does not have"},
	{kindEnv, "CCY_LIFECYCLE_WARN_MINUTES", "a seat's lifecycle, which a job does not have"},
	{kindEnv, "CCY_CACHE_LIMIT_MIB", "not passed on: a job's package caches are held to the default limit by the same entrypoint"},
	{kindEnv, "CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS", "the declared tool surface of a job class has no team tools"},
	{kindEnv, "CLAUDE_CODE_DISABLE_MOUSE_CLICKS", noTerminal + "no mouse"},
	{kindEnv, "MAX_THINKING_TOKENS", "not passed on: a job's thinking budget is the image's default"},
	{kindEnv, "TERM", noTerminal + "no terminal type"},
	{kindEnv, "COLORTERM", noTerminal + "no colours"},
	{kindEnv, "FORCE_COLOR", noTerminal + "no colours"},
}

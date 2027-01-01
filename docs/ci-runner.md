# Running ccy from a CI job

`ccy` has a non-interactive path for a CI job. It asks nothing: every input is declared, and a
missing or wrong one is an exit that names it.

```sh
CCY_NON_INTERACTIVE=1 CCY_CI_CLASS=A CLAUDE_CODE_OAUTH_TOKEN="$TOKEN" \
  claude-yolo --prompt "Review this change" [--container-name NAME]
```

Run it in the checkout's root. The checkout is mounted at `/workspace`.

## Inputs

| Input                     | Meaning                                                                                  |
| ------------------------- | ---------------------------------------------------------------------------------------- |
| `CCY_NON_INTERACTIVE`     | Anything but empty or `0` selects this path. A terminal is never tested.                 |
| `CCY_CI_CLASS`            | The job class, `A` or `B` (below). Required.                                             |
| `CLAUDE_CODE_OAUTH_TOKEN` | The caller's Claude token. Required. Goes to the container by name, never in argv.       |
| `GH_TOKEN`                | Optional, passed through as given. ccy mints nothing and never chooses a token's scopes. |
| `CCY_CI_IMAGE`            | Optional image to run. Default: the checkout's project image, else `claude-yolo:latest`. |
| `CCY_CI_MCP_CONFIG`       | Optional absolute path of an MCP config, mounted read-only, with `--strict-mcp-config`.  |
| `--prompt TEXT`           | The job's instruction. Required.                                                         |
| `--container-name NAME`   | Optional. ccy uses the name and never removes the container.                             |

Exit status: the container's own. `64` is a wrong argument, `78` a missing or wrong declared
input; both exist only on this path. ccy itself writes nothing into the checkout.

## The same launch as an interactive ccy

A scriptable ccy is not a lighter ccy. It is the interactive launch's own container run, with the
same image entrypoint, the same `/workspace` mount of the checkout, the same cgroup, pids and
memory limits, and the same gate: the engine must report itself rootless (podman, or rootless
docker, as interactively), or nothing runs. It never runs claude on the host. The image is the
one an interactive launch of the checkout would pick: `CCY_CI_IMAGE`, else `claude-yolo:<project>`
when the checkout has a `.claude/ccy/Dockerfile` (built on the runner with `ccy --rebuild`; this
path never builds), else `claude-yolo:latest`. Inside the container the entrypoint links
`/root/.claude` to `/workspace/.claude/ccy` and sources the checkout's `ccy.env` and
`ccy.env.local`, as it does interactively. The host's own `~/.claude` is mounted in neither.

What a job does not get is named here, and a test reads the launcher's run so a flag added there
must be either in the job or in this list (`internal/ccylaunch/ci_differences.go`):

- **Mounts and env of the desktop, not of a job**: `/tmp/claude-config-import` (the host's git
  config), `ccy_env_local_mount_args` (the install's own `ccy.env.local`), `CCY_EXTRA_MOUNTS`,
  `CCY_HOST_HOSTNAME`, `TZ`.
- **Approved by a person, so not by a job**: `load_project_mounts` (a project's extra binds).
- **No terminal and no operator**: `GUI_MOUNTS`, `GPU_DEVICE_FLAGS`, `DEBUG_MODE`,
  `DEBUG_ENTRYPOINT`, `CLAUDE_CODE_DISABLE_MOUSE_CLICKS`, `TERM`, `COLORTERM`, `FORCE_COLOR`.
- **No SSH key or identity is chosen, the token is the credential**: `SSH_MOUNTS`,
  `SSH_KEY_PATHS`, `SSH_AGENT_FORWARDED`, `SSH_CONFIG_EXTRA_B64`, `SSH_KNOWN_HOSTS_PINS`,
  `GITHUB_SSH_443`, `GITHUB_USERNAME`, `CCY_SESSION_TOKEN_NAME`. The labels `ccy-github`,
  `ccy-token` and `ccy-ssh-keys` are set, and are empty.
- **The job's network and tools are declared, not chosen**: `NETWORK_FLAG` (the services'
  network, `ci-network`), `CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS` (a job class has no team tools),
  `MAX_THINKING_TOKENS`.
- **The package caches' limit is not passed on**: `CCY_CACHE_LIMIT_MIB`. The entrypoint holds a
  job's caches to the default limit.
- **The interactive supervisor and a seat's lifecycle, which a job has neither of**:
  `CCY_CLAUDE_WRAPPER`, `CCY_NO_SUPERVISOR`, `CCY_LIFECYCLE_LAUNCH_ID`,
  `CCY_LIFECYCLE_MAX_AGE_SECONDS`, `CCY_LIFECYCLE_DEADLINE_EPOCH`, `CCY_LIFECYCLE_WARN_MINUTES`.

A job adds `--disallowedTools` for its class, `-p PROMPT`, an optional read-only MCP config and
the declared services' network.

## The tool surface

One table (`internal/ccylaunch/toolsurface.go`) feeds the `--disallowedTools` flag, the startup
assertions and this page.

| Class | For                       | Withdrawn tools                 |
| ----- | ------------------------- | ------------------------------- |
| A     | `push`, `pull_request`    | Edit, Write, NotebookEdit       |
| B     | `issues`, `issue_comment` | Bash, Edit, Write, NotebookEdit |

**The tool surface is not a security boundary.** Removing Edit and Write does not make a job
read-only: Bash can write, and can push. Only the scope of the token the caller supplies stops a
push, so give a read-only job a token without push scope.

MCP is by `--mcp-config` with `--strict-mcp-config`, a server at a time. No `mcp__` name appears
in a denylist: such an entry fails open on a typo.

Startup assertions, each able to fail: (1) the image's `claude --help` still has
`--disallowedTools`; (4) the table is coherent (no `mcp__` name, class A keeps Bash). Assertions
(2) the tools a session reports equal the declared set, a diff both ways, and (3) class A has Bash,
run on a captured list:

```sh
CCY_NON_INTERACTIVE=1 CCY_CI_CLASS=A claude-yolo --assert-tools OBSERVED.txt DECLARED.txt
```

Both files hold one tool name per line.

## Services and networking

A project that needs services (a database, a cache) declares them in its own `.claude/ccy/`:

- `ci-compose.yml`: the compose file.
- `ci-network`: one line, the network those services create.

ccy starts the services before the job, puts the job on that network, and tears down only what it
started. Services already running are the caller's and are left alone. A teardown that fails is
reported on stderr and never replaces the job's exit status. A missing `ci-network`, a network the
services did not create, or a missing compose tool is exit 78.

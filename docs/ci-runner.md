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
| `CCY_CI_IMAGE`            | The image to run, default `claude-yolo:latest`. It must exist: this path never builds.   |
| `CCY_CI_MCP_CONFIG`       | Optional absolute path of an MCP config, mounted read-only, with `--strict-mcp-config`.  |
| `--prompt TEXT`           | The job's instruction. Required.                                                         |
| `--container-name NAME`   | Optional. ccy uses the name and never removes the container.                             |

Exit status: the container's own. `64` is a wrong argument, `78` a missing or wrong declared
input; both exist only on this path. `ccy.env` is not sourced, and nothing is written into the
checkout.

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

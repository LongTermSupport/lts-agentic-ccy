# lts-agentic-ccy: agent instructions

ccy runs Claude Code agents in rootless Podman containers. This repository is ccy's home, being
extracted from fedora-desktop (README.md, and the plan in `CLAUDE/Plan/00001-ccy-extraction/`).

## Critical rules

### Fail fast: hard rule

- Every bash script starts with `set -euo pipefail`.
- No silent failure: an operation that should succeed fails loudly with a clear message.
- Never skip and continue, never `|| true` to hide an error, never `_ = err` in Go.
- A step that depends on another never runs when that one failed.

### Defence Before Fix: hard rule

A defect is fixed as a class, never as one instance. Before the fix: name the class and its
hazard, write a detector rule for it, prove the rule red on the defect, sweep the whole repository
and fix every instance it finds, make the rule blocking in QA, and only then fix the original.
Leaving a known instance unfixed, suppressing or narrowing a rule is the owner's decision, never an
agent's. Go rules are `go/analysis` analyzers run by go-qa-ci (its README, "Writing rules"); bash
rules are semgrep rules or the language's own linter. A class no detector can express is said so,
then fixed conventionally.

### Tooling is Go

New tooling is written in Go. Bash is kept only for very small helpers and for the launcher and
libraries ccy already carries, which are ported to Go when reworked and never grow. Go code is
typed, linted, unit tested through fakes, and gated by go-qa.

### Public repository: nothing install-specific

This is a public repository. Never commit credentials, personal information, or anything that
identifies a particular install: no container names, project names, checkout paths, hostnames,
usernames, team or seat names, network names or machine identifiers, in code, docs, plans,
journals, commit messages or issues. Use placeholders (`container-A`, `project-B`, `<repo>`).
CI runs gitleaks over the tree and the history, and a denylist scan built from the
`PRIVATE_TERMS` repository secret; a term found in history can only be removed by a force-push, so
get it right the first time.

### QA before every commit, CI gates `main`

- Run the Go gate before each commit: `go -C qa tool go-qa --root .. run --no-fix`.
- Push work to `ci/<topic>`. `main` moves only by fast-forward to a commit CI passed on its
  `ci/<topic>` push. Branch protection on `main` requires the CI checks and signed commits, and
  forbids force-push and deletion.
- Every commit is signed.
- Push after every commit: GitHub is the backup.

### Git safety

No `sed`, no `git stash`, no amend, no `reset --hard`, no force-push. Commit work in progress
rather than stash it.

## Core design principles

- **YAGNI**: no speculative code. Delete unused code.
- **DRY**: one place for each fact; reference it, never copy it.
- **Idempotent**: every operation is safe to run twice.
- **Security first**: no hardcoded secrets, validate inputs, least privilege.
- **Self-documenting**: clear names; comments explain why, never what or when.

## Plans

Non-trivial work is planned in `CLAUDE/Plan/` ([CLAUDE/PlanWorkflow.md](CLAUDE/PlanWorkflow.md)).
Create a plan with `CLAUDE/Plan/mkplan.bash "<kebab-name>"`, never by hand, and journal with
`CLAUDE/Plan/mkplan.bash --journal <plan> <category> <body-file>`. Plan state is committed with the
work it tracks.

### Hooks Daemon

This project uses [claude-code-hooks-daemon](https://github.com/Edmonds-Commerce-Limited/claude-code-hooks-daemon) for automated safety and workflow enforcement.

After editing `.claude/hooks-daemon.yaml` — restart the daemon using the `hooks-daemon` skill:

- **Restart**: use the `hooks-daemon` skill with args `restart`
- **Health check**: use the `hooks-daemon` skill with args `health`

A fresh clone provisions the daemon with `bash .claude/provision.sh` (gitignored, per checkout).

**Key files**: `.claude/hooks-daemon.yaml` (handler configuration). **Documentation**: `.claude/hooks-daemon/CLAUDE/LLM-INSTALL.md`

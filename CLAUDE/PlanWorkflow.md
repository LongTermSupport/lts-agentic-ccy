# Planning Workflow

**Read first:** [CLAUDE/core/PlanWorkflow.core.md](core/PlanWorkflow.core.md), the hooks daemon's
core guidance and the baseline everything below extends. That file is daemon-owned and replaced
on every daemon upgrade, so never edit it and never copy its content here.

This file holds what is particular to lts-agentic-ccy.

## This repository

- A Go repository. The QA gate is go-qa-ci's `go-qa`: `go -C qa tool go-qa --root .. run --no-fix`.
  Test first: the TDD guard denies a new source file without its `_test.go`.
- Create a plan with `CLAUDE/Plan/mkplan.bash "<kebab-name>"`, add its row to
  `CLAUDE/Plan/README.md`, and journal with
  `CLAUDE/Plan/mkplan.bash --journal <plan> <category> <body-file>`, never by hand.
- Plan QA blocks at edit and at commit (`.claude/hooks-daemon.yaml`, `plan_workflow.qa`); run
  `.claude/hooks-daemon/bin/hooks-daemon plan-qa --sweep` before a plan commit.
- Plan state is committed with the work it tracks, pushed to `ci/<topic>`, and reaches `main` only
  through a signed merge commit CI passed on (CLAUDE.md, "QA before every commit").
- Plans are public. Nothing install-specific goes in a plan or a journal (CLAUDE.md, "Public
  repository").
- A plan that receives code from fedora-desktop names the fedora-desktop commit it came from and
  carries a `HANDOVER.md` saying how to read that code's earlier history there.

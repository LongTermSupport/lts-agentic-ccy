# Plan 00011: session tooling defect reports

**Status**: In Progress
**Created**: 2026-12-09
**Owner**: dev
**Priority**: Medium

## Overview

Sessions that run ccy, ccy-teams and the team tooling work on other repositories, on other
machines. They find defects in that tooling, but they do not know which repository owns it, and
the three repositories are public, where an issue cannot be retracted. Issue 145 asks that a
session can file such a defect in the right repository with a generated body that cannot leak
what runs on the machine, as the hooks daemon's `issue-report` does for its own tracker.

The design is that one small Go command builds the body from a closed field set and refuses text
that looks like an install detail, and a skill the ccy image ships tells a session when and how
to use it. The command never files; filing is a separate, visible step.

## Decisions (issue 145 asks the owner; the owner is away, so these are the defaults, sent to the

coordinator to park, and each is cheap to reverse)

1. The skill ships in the ccy image, in the skills directory the image already carries for every
   ccy session, not in the teamchat plugin (that repository is not this one's to change).
2. The generator is a new command, `ccy-defect-report`, built from `cmd/ccy-defect-report` in the
   image's builder stage beside `ccy-start-claude`: a session in a container has neither
   `ccy-teams` nor `ccy-sessions`, which run on the host.
3. The command only prints a body. A session files with `gh issue create --body-file` after
   showing the body to whoever supervises it; the skill says so, and names `gh` as the one filing
   route. A team that wants every report to pass through its coordinator first routes it there
   with its own rule; ccy does not decide that.

## Goals

- A session can run `ccy-defect-report --tool <name> ...` and get a body for the repository that
  owns the tool: ccy, teamchat or go-kit, from one table in this repository.
- The body is built from named fields only, so nothing the session did not put in a field can
  appear in it.
- A field that looks like an install detail is refused, naming the field and the class of match,
  never the matched text.

## Non-Goals

- Filing the issue. The command prints; `gh` files.
- Redacting by editing the text. A match is a refusal, so the author rewrites it.
- Reporting defects in the hooks daemon (it has its own `issue-report`) or in a project's own code.

## Tasks

### Phase 1: the generator

- [x] ✅ **Task 1.1**: `internal/defectreport`: the repository table (tool to repository), the
  closed field set (tool, version, summary, what happened, expected, steps, exit status) and the
  body renderer, tests first.
- [x] ✅ **Task 1.2**: the refusal rule: absolute paths under a home or workspace-specific
  directory, host names with a dot, IP addresses, e-mail addresses, token and key shapes, and
  container, team and seat handles; each a class with a test of its own, red first. The refusal
  names the field and the class, never the text.
- [x] ✅ **Task 1.3**: `cmd/ccy-defect-report`: a flag for each field, the body on stdout
  (`--title` and `--repository` print the other two things filing needs), exit 64 for a bad flag
  and 65 for a refused field, with its own tests.

### Phase 2: the image and the skill

- [x] ✅ **Task 2.1**: build it in the builder stage, add its paths to the archive list, the
  image-version-bump paths and the `builder-context` check, and bump the container.
- [ ] ⬜ **Task 2.2**: the skill: when a session meets a defect in this tooling, how to gather the
  fields, to run the command, to show the body, and to file with `gh`; and what never to put in
  a field. Parked for the owner: the hooks daemon's markdown guard refuses a new `SKILL.md` under
  `files/opt/claude-yolo/skills/`, and its own fix is an `allowed_markdown_paths` entry in the
  daemon's config, which loosens a guard (the coordinator holds it for the owner's list).

### Phase 3: release

- [ ] ⬜ **Task 3.1**: changelog, version, gate, CI, tag, verify, close issue 145.

## Success Criteria

- [ ] A body for each tool names its repository and carries only the field set.
- [ ] Every refusal class has a test that fails without it.
- [ ] The image builds the command and the `builder-context` stage passes.

## Delivery & Milestones

- None yet.

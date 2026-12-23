# Plan 00019: ssh extra aliases

**Status**: Complete (delivered in merge commit 54a7a15, released as v0.1.46)
**Created**: 2026-12-17
**Owner**: dev
**Priority**: Medium

## Overview

A box provisioned with one read/write deploy key per repository, each bound to its own ssh-config
`Host` alias, cannot give one container two such repositories. ccy renders a `Host` stanza for
exactly one alias, the one in the project's own remote: the launcher library's
`detect_project_github_alias` fills one set of variables and `compose_ssh_alias_exports` renders one
stanza into `SSH_CONFIG_EXTRA_B64`, which the entrypoint appends to `~/.ssh/config` (issue 207).

A launch should be able to name extra aliases, each resolved the way the project alias is (it
must bind to GitHub and its identity file must exist), mounted read-only, rendered as its own
`Host` stanza with one key and `IdentitiesOnly yes`, and pinned in known_hosts. A bad alias refuses
the launch before anything starts.

The launcher's bash may not grow (CLAUDE.md, "Tooling is Go"), so the new alias handling is Go;
where it joins the existing single-alias path without growing the bash is Phase 1's question.

## Goals

- A repeatable launch flag names extra ssh aliases, and the project's ccy configuration can set
  them too.
- Each alias renders its own stanza naming its own key and nothing else, its key mounted read-only,
  its host and port pinned in known_hosts.
- A missing key, a non-GitHub alias and a duplicate or colliding alias are each refused with a
  clear message, and nothing starts.
- One alias, or none, behaves byte for byte as today (the launch goldens do not change).

## Non-Goals

- Changing how the project's own alias, account keys or agent forwarding work.
- A deploy key's reach: a key reaches one repository, read-only unless registered read/write.

## Tasks

### Phase 1: Design

- [x] ✅ **Task 1.1**: Read where the project alias's key is mounted and where `SSH_KEY_PATHS`,
  the stanza and the pins reach the container, decide where the Go resolution and rendering join
  the launcher without growing the bash, and journal the choice and the alternatives. Chosen with
  the coordinator's agreement: the extra aliases ride the existing key loop (one mount, staging
  and probe path for every key) and a Go package resolves and renders. The pins already take a
  list (`_ccy-pin-host-keys` splits on whitespace) and several stanzas already travel in one
  value, so the image does not change.

### Phase 2: Build, test first

- [x] ✅ **Task 2.1**: Resolve an alias in Go through the launcher's fakes (the `ssh -G` check:
  binds to GitHub, identity file exists), red first. `internal/sshalias`.
- [x] ✅ **Task 2.2**: Render one stanza per alias with its own key and `IdentitiesOnly yes`,
  and the known_hosts pins, red first.
- [x] ✅ **Task 2.3**: Refuse a missing key, a non-GitHub alias, a name that could inject an ssh
  option or a config line, and a duplicate, colliding or key-sharing alias, red first.
- [x] ✅ **Task 2.4**: The flag reaches the launch and survives a restore: the launcher's flag
  parser, the new `lib/ssh-alias.bash` (refuses, naming `_ccy-ssh-alias`, when the command is
  missing), `keepValueFlags` in `internal/registry/restore.go` and the bash list it is held to;
  with no extra alias the launch goldens do not change (parity suite green). Left out as known
  limits: a restore-time pre-check of an alias key (the launch itself refuses with the same
  reason), the last-launch record replaying aliases (a Quick Launch replays the key, which is
  safe: no stanza, nothing widened), and a project-configuration setting.

### Phase 3: Ship

- [x] ✅ **Task 3.1**: `docs/ccy.md` "SSH and GitHub" names the flag and its limits; the
  launcher version bumped to 0.1.46 (issue 213 took 0.1.45); gate, an independent
  security-focused review (five findings, all fixed test first), landing, release v0.1.46 whose
  notes name the new host command `_ccy-ssh-alias` for the play's install list, issue 207
  commented and closed. The help goldens were re-recorded from the bash launcher for the new flag.

## Success Criteria

- [x] Two aliases render two stanzas, each naming its own key and nothing else, shown by a test.
- [x] A missing key, a non-GitHub alias and a duplicate alias are each refused and start nothing.
- [x] One alias, or none, is unchanged (the launch goldens did not change; only the help text
  gained the flag).
- [x] The Go gate passes and CI is green on the landing merge.

## Delivery & Milestones

- Issue 207.

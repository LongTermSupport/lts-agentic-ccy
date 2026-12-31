# Plan 00060: reader seat launch

**Status**: In Progress
**Created**: 2026-12-30
**Owner**: dev
**Priority**: Medium

## Overview

Issue 374: a seat that reads untrusted text runs as an ordinary ccy session in its own
repository, locked down by the launcher as well as by the project's own rules. The issue holds
what must be true; this plan holds how ccy does it.

## Goals

- A reader launch holds no credential beyond its model sign-in and the one reader secret.
- Its network reaches the model service and nothing else; a local service is reached through a
  Unix socket.
- The launcher refuses to start a reader whose run arguments carry anything it does not list.

## Non-Goals

- The reader's repository, tools and prompts: they belong to the project that declares them.
- The mail-room seat (issue 381): it needs the team bus, and follows this plan.

## Design

### Declaring a reader

A Go command of its own, run in the reader's checkout; the bash launcher is not touched. It
builds the whole run argv: the image already built, the checkout, the sign-in of the token named
on its command line, and the label `ccy-duty=reader`, and hands it to the step every launch passes
through (`_ccy-network-policy launch`). No forge token or SSH key can be read, because nothing in
it reads one. The label is what that step acts on, as for the liaison seat (`internal/seatwall`).

### The wall

`internal/seatwall` gains a second profile: the same allowlist of options, mounts and variables,
with the checkout read-only, plus exactly the socket folder, `MAIL_ADAPTER_READER_TOKEN` (by
name), and `label=type:ccy_reader_t`. The entrypoint's read-only seat mode also installs no skill
and no plugin.

The socket folder is named in a host file of the checkout that no container sees, never in the
repository: `~/.config/claude-yolo/reader/<checkout key>`, one absolute path. Every other launch refuses an extra mount of that folder.

The launcher picks that folder: it must be a folder the service makes for its own socket,
holding nothing else. No other launch may mount it.

### The command

The reader profile runs Claude Code without the permission bypass:
`--permission-mode dontAsk --tools "" --strict-mcp-config --disable-slash-commands`, with the one
`--mcp-config` file the project names. ccy sets these; the project cannot widen them. Each flag
is checked against the CLI reference and on the pinned version before it is relied on.

### Closed network

A third policy mode beside the default and `off`: the output chain drops by default. It accepts
loopback and TCP 443 to the model service's published inbound ranges
(<https://platform.claude.com/docs/en/api/ip-addresses>), held in one Go table. No DNS: the model
host name is pinned with `--add-host`. `CCY_NETWORK_ALLOW` does not widen a reader. Where the
policy cannot be enforced, the reader does not start (the default mode's warn-and-run does not
apply). Non-essential traffic is turned off in the seat's environment.

### SELinux

The launcher passes the reader's container type; the host policy that defines it, and allows the
socket, is the host installer's. A launch on an enforcing host without the type is refused.

### A fresh session per job

The session ends when the job is answered and the next starts from nothing: no `--continue`, no
resume, no writable state kept. How it is woken is the adapter's open decision.

## Open questions

- The hooks daemon lives in the checkout (`.claude/hooks-daemon/`), not in the image, and writes
  state. With a read-only checkout it needs either a daemon in the image or a writable mount for
  its state alone. To settle by trying it, before Phase 3.
- What wakes the reader, and what ends its session after an answer.

## Tasks

### Phase 1: the closed network

- [x] ✅ **Task 1.1**: tests for the closed rules, then the policy mode; refused where it cannot
  be enforced.

### Phase 2: the wall and the flag

- [x] ✅ **Task 2.1**: tests for what the reader profile strips, adds and refuses, then the profile.
- [ ] ⬜ **Task 2.2**: the reader's launch command: no forge token, no key, no bus.
- [ ] ⬜ **Task 2.5**: a restore brings a reader back (a later unit: a first live reader is started
  by hand).
- [ ] ⬜ **Task 2.3**: the socket folder and the secret; the folder refused elsewhere.
- [ ] ⬜ **Task 2.4**: one exported function reads the duty label, used by `internal/netpolicy`
  and `internal/seatwall` alike.

### Phase 3: the command and the image

- [ ] ⬜ **Task 3.1**: the locked command line; the entrypoint installs nothing of its own.
- [ ] ⬜ **Task 3.2**: the hooks daemon question settled and built.

### Phase 4: proof

- [ ] ⬜ **Task 4.1**: a run on a real host shows: no credential, checkout not writable, only the
  model reachable, the socket reachable, only the declared tools, deny rules and hooks binding.

## Success Criteria

- [ ] Task 4.1's run passes, and each refusal above has a test.

## Delivery & Milestones

- Plan written.

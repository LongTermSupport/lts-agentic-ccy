# lts-agentic-ccy

ccy ("Claude Code YOLO") runs Claude Code agents in rootless Podman containers, one sandbox per
session, with a network policy, a session registry, restore across a reboot and agent teams on the
teamchat bus. This repository is ccy's own home: the launcher, its Go commands (sessions,
registry, restore, conversation, transcript, ccy-teams, ccc, cc and the freeze tools), the container
image sources, the supervisor plugins and ccy's documentation.

## Status

**Being extracted, no code yet.** ccy is being moved here from
[fedora-desktop](https://github.com/LongTermSupport/fedora-desktop), where it grew up inside a
Fedora workstation's Ansible repository. The extraction carries no history: the code arrives as one
clean initial import that names the fedora-desktop commit it was taken from, and its first plan
carries a `HANDOVER.md` that says how to read each file's earlier history there.

Until then this repository holds the scaffolding the code lands into: the Go module, the QA and CI
gates, and the agent tooling. The work is planned in
[CLAUDE/Plan/00001-ccy-extraction/PLAN.md](CLAUDE/Plan/00001-ccy-extraction/PLAN.md).

## Related repositories

- [lts-agentic-go-kit](https://github.com/LongTermSupport/lts-agentic-go-kit): the shared Go
  leaves ccy imports.
- [lts-agentic-teamchat](https://github.com/LongTermSupport/lts-agentic-teamchat): the agent-team
  bus ccy-teams drives.
- [go-qa-ci](https://github.com/LongTermSupport/go-qa-ci): the QA and CI toolchain every gate
  here runs.

## Development

The Go module is `github.com/LongTermSupport/lts-agentic-ccy`. The QA gate is go-qa-ci's `go-qa`,
pinned by the `tool` directive of `qa/go.mod` and configured by `qa/go-qa.toml`:

```bash
go -C qa tool go-qa --root .. run --no-fix
```

Work is pushed to a `ci/<topic>` branch; `main` moves only to a commit CI passed. Agent rules are in
[CLAUDE.md](CLAUDE.md).

## Licence

MIT, see [LICENSE](LICENSE).

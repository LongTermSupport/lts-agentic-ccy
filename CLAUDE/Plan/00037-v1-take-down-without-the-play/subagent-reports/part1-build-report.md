# Part 1 build report (issue 299)

Built: a declared v1 team is taken down by the declaration edit, then the installed
`agent-bus-install remove`; installer, Element play and sudo are got before anything changes;
`checkPlay` requires the file; role changes and the Element set-up check their play before editing.

Not run: any test, `go test` red on the old code, the Go gate (waiting for a test turn).
`go vet` passed over `internal/agentbus` and `internal/teams/...` (type check only).

To run:

```bash
go test -p=2 ./internal/agentbus/ ./internal/teams/...
go -C qa tool go-qa --root .. run --no-fix
```

Red proof: the new tests use names the fix adds (`agentbus.InstallerPath`, the `canApply`
argument of `roles.New`), so on the old code they fail to compile rather than fail. To see them
fail on behaviour, keep those two names and revert the bodies of `ops.checkPlay`,
`ops/takedown.go`, `roles.Change` and `login.setUpClient`.

Open: part 2's choice (PLAN.md); no `CCY_VERSION` bump or changelog entry.

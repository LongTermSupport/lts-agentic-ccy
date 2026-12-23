## 04:53 · decision · —

Phase 1 built. Choices a reader of the diff would not get from it:

- The mount goes in `_ccy-network-policy launch`, the Go step every session's `run` already goes
  through, so no launcher bash grows.
- The writer runs the usage reader in its own process. A first cut ran `ccy` by name, which a unit
  cannot find (it is a shell alias), so it would have written `report-failed` on every host. The
  failover engine's `readUsage` still runs it by name: its own unit, a rule first.
- The package tests for the writer were red only as a missing package; the mount's tests and the
  reader's were red on behaviour.

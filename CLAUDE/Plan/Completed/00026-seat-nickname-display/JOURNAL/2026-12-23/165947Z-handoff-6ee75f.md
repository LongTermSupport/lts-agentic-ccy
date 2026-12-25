## 16:59 · handoff · —

Queued during the same wind-down, for after the reboot and behind the v0.1.72 release:

- A design unit from the coordinator: one command surface for `ccy`, `ccy-sessions` and
  `ccy-teams` (one verb each to start a seat, restart a stopped one, restore after a reboot,
  switch token and see what runs; short output naming the one safe next command; the bare
  `cc --teams` defect, issue 117; an owner page on restarting seats). Issue and plan are opened
  together; a sub-agent drafts, an independent reviewer reads, and nothing is built before that
  review. The coordinator is then sent a six-line plan and the draft's path.
- Issue 117 was read again in the code: the finding and the workaround are in a comment there.

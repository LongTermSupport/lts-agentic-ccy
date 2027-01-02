## 09:50 · action · —

Issues 380 and 378, with the toolchain pins.

- Restore: the held pane and the restore's own report name the session and the command that runs the restore again.
- Seats: a session's close keeps the record of a seat taken since that session last recorded its conversation, and says so. Tests cover each way a record is written.
- One existing seat test's fixture now orders the session's record after the seat's, as a launch writes them.
- Pins: go-qa-ci v0.31.0 (ci.yml, public-safety.yml, qa/go.mod), actions-qa-ci v0.8.9 (ci.yml). No release.yml change.

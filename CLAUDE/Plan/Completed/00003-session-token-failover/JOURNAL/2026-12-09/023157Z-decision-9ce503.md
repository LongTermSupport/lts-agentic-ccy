## 02:31 · decision · —

Decisions where the spec was silent, none verifiable against a real ccy here (only fakes):

- The command directory is cmd/ccy-session-token-failover: Go ignores directories starting with an underscore, so the _ prefix rename waits for the issue 96 rename of every command.
- `-n` and `--dry-run` both mean: judge and say, change nothing.
- A kept copy of a session's record (moved/<session>) is written before the move and dropped when the session is confirmed back; a copy found with no tmux session is put back whole (E18).
- The hooks daemon evidence directory is looked up under the session's directory at .claude/hooks-daemon/untracked, else untracked.
- A record is never retargeted from its kept copy.
- Re-declaring a lost record drops the fresh flag when a conversation exists.
- E15 counts the sessions a restore would start through conversation.StartPlan; a record it cannot judge counts as one that would start.
- An interrupt is honoured at phase boundaries of a move; the phase reached is printed.
- Output write failures turn a clean exit into status 5 (sink in cli.go); random draw failures are errors, not zero jitter.
- registry.Store gained Raw and PutRaw so the command keeps and puts back a record's bytes without naming files itself (analyzer project_record_file_by_name).

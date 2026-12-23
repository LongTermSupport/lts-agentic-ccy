## 13:43 · finding · — — the tier-3 landing failed in CI on defects a host without tmux could not show

The first landing attempt of the tier-3 port failed in CI on two defects that no run on the author's host could show: a ported real-tmux test asserted the old bash exit status 1 where the Go binary exits 75 while a session is still being set going, and a ported ssh-agent-filter test read a log buffer while the process's stderr goroutine wrote it (a data race under -race). The host had no tmux, so the tmux tests had never run anywhere; the race detector had not been run on the new tests.

Finding: the real-tmux tests and the `-race` run must also run locally, in a container that has tmux, before a push, so CI is never the first place they run. A suite whose tests cannot run on the author's host is unproven until a run with the real tool, and a green gate on a host without it says nothing about those tests.

The gate did its job: main did not move, and the fix is on the branch that held the defect.

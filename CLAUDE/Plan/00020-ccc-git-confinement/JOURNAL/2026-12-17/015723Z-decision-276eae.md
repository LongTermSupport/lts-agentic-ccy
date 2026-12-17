## 01:57 · decision · — — The independent review's findings and what was done

The independent security review of this branch (report in subagent-reports/) found no path by which a session runs code on the host or reads outside the folder through ccc's own git calls, and found the tests overclaiming.

Acted on: the programs test was vacuous because core.sshCommand made the snapshot refuse before any git verb ran; it is now one test per plant with its own control, each protected run must succeed and commit the session's work, and the sshCommand and gitfile refusals are asserted by error identity. The pager and editor plants were dropped: git starts them only on a terminal, so no control can show them running. A .git that is a link or a file is now refused before the session (red first). The guide text says the history is read-only, and an argv test forbids privilege flags.

Not acted on here: nested repositories staged as gitlinks belong to the kit, handed to its seat. A run under podman proving the bind is open: this host has no rootless engine, so the changelog says the bind is shown in the arguments, not by a run.

## 12:05 · action · —

Issue 386. The class: a test cleanup waits on a command bound to the test's context, which Go cancels before cleanups run, so whether the wait reports the cancellation turns on timing. The rule project_cleanup_wait_context (qa/rules/cleanupwait.go) was red on six waits in three packages, the one CI hit among them; all six now detach the command from the test's context and end the process in the cleanup before waiting.

## 20:35 · finding · — — The build, its review and the first gate

Tasks 2.1, 2.2 and 3.1 are built on the topic branch and the Go gate passes: every static stage, and
the failing tests are the 20 the build host cannot run, as at the baseline.

The independent review found three things. A prune that failed, or left the caches over the limit,
made the start's one-off check exit non-zero, which under the entrypoint's `set -e` would have stopped
the container's start; only a bad setting or HOME may stop it, and the check now says the failure and
exits zero. The start's check had no deadline, so a hung tool could hold the start; it now has two
minutes. The size walk and the tools' prune commands use different directories if a tool's
cache-directory variable is set; the image sets none, and the package documents that.

The first gate run also found the entrypoint tests run everything after the agent bus marker with only
`exec` stubbed, so the cache cap's lines sit before that block, and the CI path's table of differences
and the CI runner doc each had to name the new setting as not passed on.

## 09:28 · decision · —

The owner directed two reversals of the first CI path, relayed by the coordinator on issue 138.

First: a scriptable ccy is the same container launch as an interactive one and never runs outside a
rootless engine. The CI path now runs in the checkout's project image (CCY_CI_IMAGE overrides),
carries the ccy-project label and the skip-permissions environment, and every other difference from
the launcher's run is named with its reason in ci_differences.go and docs/ci-runner.md. A test reads
the launcher's run block, so a flag added there is either in the job or in that table. The engine
gate stays the interactive one: podman, or rootless docker; the owner may refuse docker on this
path, which is one condition in engine.RunJob.

Second: ccy mounts no Go cache by default, in either path. A Go project keeps its caches inside the
checkout through its own ccy.env. Cost accepted: a Go project that sets nothing has its caches in the
writable layer again, and its exit is slow again; a fresh clone starts cold; nothing bounds the size.

Not measured: the first-build cost of an empty cache, since no engine runs here.

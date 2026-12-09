## 05:39 · decision · —

Decisions taken without the owner (the owner could not be asked); each is reversible, and each is
stated on issue 138 so the owner can reverse it.

1. ccy never chooses a token's scopes. The caller supplies the token in the environment. The docs
   state plainly that removing Edit and Write does not make a job read-only (Bash can write), that
   only the token's scope stops a push, and that the tool surface is not a security boundary.
2. ccy.env is not sourced on the CI path: every input is a declared variable, so a job's behaviour
   is visible in its own workflow and not in a file on the runner.
3. The link from /root/.claude to the checkout is not kept: the spec shows no hard need on a path
   that mounts no config import and restores no session.
4. The path runs an image that exists (CCY_CI_IMAGE, default claude-yolo:latest) and fails with 78
   naming how to build it. Building and hashing a project image stays in the bash launcher, which
   must not grow; porting the build to Go is a separate piece of work.
5. MCP: only the mechanism, --mcp-config plus --strict-mcp-config for a caller-declared file, and
   no mcp\_\_ name in any denylist. No server implementation.
6. A compose teardown that fails is reported on stderr and never replaces the job's exit status.

# Security review: --ssh-alias (branch ci/ssh-aliases vs origin/main)

Scope: internal/sshalias/\*.go, cmd/ccy-ssh-alias/main.go, lib/ssh-alias.bash, the edits in claude-yolo and
lib/ssh-handling.bash, entrypoint.sh, cmd/ccy-pin-host-keys, internal/hostkeys. `go test ./internal/sshalias ./cmd/ccy-ssh-alias` passes. I ran `ssh -G` against a throwaway config (scratch, removed) to check two ssh behaviours.

## Findings, ranked

### F1 (medium): an alias's key is not confined to its own Host stanza; the entrypoint loads or names every mounted key container-wide

The stanza itself is sound: `Host <alias>` carries `IdentityFile <own key>` and `IdentitiesOnly yes`
(internal/sshalias/render.go:48). The weakness is outside the stanza. Every key the launcher mounts, alias keys
included, is added to `SSH_KEY_PATHS` (lib/ssh-handling.bash:1500, the `SSH_KEY_PATHS+=` line in the key loop), and the
entrypoint then does one of two things with all of them:

- Not forwarded (entrypoint.sh:189-198): `eval "$(ssh-agent -s)"` and `ssh-add` of every path. The alias deploy key is now
  an identity of the container's agent. Any connection without `IdentitiesOnly` (plain `git@github.com:...`, the `Host github.com`
  stanza, any non-matching host, and any process that talks to `SSH_AUTH_SOCK`) offers it.
- Forwarded agent (entrypoint.sh:183-187): every key path becomes `IdentityFile <path>` in the `Host github.com` stanza,
  so the deploy key for repository B is offered on every github.com connection.

Effect: the launch summary says each alias reaches its own key and no other, but the converse does not hold. The deploy key is
offered to github.com, and to any other host. GitHub authenticates the first accepted key and does not fall through to the next
key if that identity lacks access to the repository. A deploy key offered ahead of the account key therefore makes
`git clone git@github.com:owner/A` fail with a repository-access error. Ordering protects the account key only when it is
SSH_KEYS[0]; with `--ssh-alias X` given before `--ssh-key K` the deploy key is index 0 and goes first. Offering the key to
the wrong host is also a (minor) disclosure of the key's public half and a signing oracle to any code in the container, but a
process in the container can read the mounted key file anyway, so the confidentiality loss is small; the isolation claim is
the issue. The same applies to `--ssh-key` already, but the new feature advertises isolation.

Fix: for alias keys (a set the launcher knows: `Placed` from Compose), keep them out of `SSH_KEY_PATHS` so the entrypoint neither
`ssh-add`s them nor lists them under `Host github.com`; they stay reachable by `IdentityFile` in their own stanza only. That
needs the key loop to mount them but not list them, or the stanza to carry a path the entrypoint ignores. If that is out of
scope, say in docs/ccy.md that alias keys are visible to the container's agent, and add `IdentitiesOnly yes` to the
`Host github.com` stanza.

### F2 (medium): an alias with no `IdentityFile` mounts the user's default personal key

`ssh -G` prints the default identity files when a stanza names none. Measured with OpenSSH 10.0 on a stanza
`Host foo / HostName github.com`: `identityfile ~/.ssh/id_rsa, id_ecdsa, id_ecdsa_sk, id_ed25519, id_ed25519_sk, id_xmss`.
`Resolve` takes the first one that exists (resolve.go:72-78), so `--ssh-alias foo` resolves to `~/.ssh/id_ed25519`, the user's
personal account key, which is then mounted and (via F1) loaded into the agent. The user named an alias, not that key, and the
alias was meant to be a repository-scoped deploy key.

The same happens for `--ssh-alias GITHUB.COM`: the literal check at resolve.go:50 is case-sensitive, `ssh -G -- GITHUB.COM` reports
`hostname github.com` with the default identity files (measured), so it passes as GitHub with a default key. The stanza
`Host GITHUB.COM` is dead in the container (ssh matches Host patterns case-sensitively against the typed name, measured), so
only the default-key mount is the harm.

Fix: ignore identity files that ssh itself added as defaults. Cheapest reliable form: run `ssh -G` a second time against a
name that matches no stanza (for example `ssh -G -- ccy-no-such-alias.invalid` with the same config) and subtract its
`identityfile` lines; refuse with `ErrNoKey` if nothing is left. Also compare the not-an-alias check with `strings.EqualFold`.
Failing input: `ccy --ssh-alias foo` where `foo` has `HostName github.com` and no `IdentityFile`, with `~/.ssh/id_ed25519` present.

### F3 (low, hardening): port and hostname from `ssh -G` are not validated before the stanza and the pin

The hostname is allowlisted (resolve.go:64). The port is whatever follows the first space of the `port` line (resolve.go:109,
118-121) and goes into the `Port` line (render.go:48) and the pin (render.go:59). Real `ssh -G` only prints an integer, because
ssh rejects a non-numeric `Port` in its own config, and `parse` splits on `\n` so a newline cannot occur; I found no input that
reaches the stanza today. If a value such as `22 evil` ever arrived, the pin `github.com:22 evil` would be split by
`strings.Fields` in the Go helper and in ccy-pin-host-keys into `github.com:22` and `evil`; `CheckPins` accepts `evil` because
a pin without `:` is not checked (hostkeys.go:185-188), and `Lines`/`pinName` would pin GitHub's keys under the name `evil`.
`443\n` cannot occur (split by line, trimmed). Fix: in `Resolve`, accept the port only if it is 1-5 digits within 1-65535, and
refuse otherwise (`ErrBadPort`); optionally make `checkPin` require a `:` so a bare token is a refusal.

### F4 (low): the destination of an alias is reduced to host and port

`ProxyJump`, `ProxyCommand`, `CertificateFile`, `IdentityAgent` and the like in the host's stanza are dropped, with no message.
In the container the alias reaches GitHub directly with the bare key. This is not a leak, only a silent difference; if the
host's stanza needed a proxy the clone fails in the container (fails closed). Consider listing the dropped directives in the
launch output.

### F5 (info): pins and ports

An alias on `ssh.github.com:443` is probed by the launcher against github.com:22 or the global 443 mode, not its own port
(ssh-handling.bash:1516-1522 only special-cases the project alias). On a network that blocks 22 the probe fails and the launch
is refused (fail closed); the auto-fallback applies only to index 0.

## Answers to the questions

1. Read-only and naming. Non-staged: `-v key:/root/.ssh/key_N:ro` (ssh-handling.bash, the `SSH_MOUNTS+=` line in the key
   loop). SELinux: a 0600 copy under a per-session tmpfs dir mounted `:ro,Z`. The host key file is never relabelled or opened for
   write. The container path comes from the key's position (compose.go:53-57, containerKey), never from `ssh -G` output, so a hostile
   IdentityFile value cannot reach the stanza. Each stanza names only its own key with `IdentitiesOnly yes`. No stanza names a
   pattern: plainName (resolve.go:85) rejects `*`, `?`, `!`, `,`, spaces, `/`, so a Host pattern cannot overlap another stanza.
   Case: `Check` lowercases and refuses `Foo` against `foo` and against the project alias (render.go:27-33); ssh matches
   case-sensitively anyway, so a case variant is dead rather than overlapping. First-match-wins: the project stanza precedes
   the extras, but its Host is the project alias (never equal to an extra by Check), and when an agent is forwarded the project stanza omits
   IdentitiesOnly, which affects only that alias. Agent identities and the `Host github.com` stanza are the exception: see F1.
2. Nothing is written to the host. The `ssh -G` call is `ssh -G -- ALIAS` with a pre-validated name, so an option or leading dash is
   impossible (resolve.go:53-56, plus `--`). The staging copy and the mounts do not modify the key. No access to the host
   ssh config beyond `ssh -G` reading it (note that `ssh -G` evaluates `Match exec` of the user's own config, as the user's own ssh does). Stanza
   text: alias (plainName), hostname (allowlist), key path (generated), port (see F3, not reachable today), no newline
   source. `CCY_SSH_ALIASES`: reset to empty at claude-yolo:609 before parsing, so an inherited value is discarded (the
   assignment is on the same line as the other NEXT_IS flags, before the arg loop), and it is rebuilt from validated tokens: each token was
   already resolved by `ccy_ssh_alias key` in the parse loop, which exits on any refusal, and again by `compose`. Word
   splitting is safe because plainName excludes whitespace and glob characters; the join uses `${..:+ }` and the consumer uses `strings.Fields`.
   The `compose` args are passed as quoted bash arrays. `--ssh-alias` as the last argument is caught by the dangling check, since it
   shares `NEXT_IS_SSH_KEY` (claude-yolo:951).
3. Pins. Pins are the union of distinct `host:port` where host is only github.com or ssh.github.com (render.go:56-64, compose.go:64-68,
   deduplicated against the existing pins and against `github.com:22`). known_hosts is one shared file, but every pin carries only GitHub's
   own published keys, so no pin widens trust beyond GitHub names: alias A on `ssh.github.com:443` makes alias B's
   same endpoint trusted, which are the same keys. The form `host:port` is exactly what `CheckPins`/`pinName` accept; port 22 is written bare and
   other ports bracketed. `22 evil` and `443\n`: not producible from `ssh -G` (F3); defence-in-depth fix suggested.
4. Failure. Every error path returns an error: resolve failure, not GitHub, no key, bad name, collision, key not mounted, bad
   base64 all return `Output{}` and exit 1 (main.go:83-85), and `ccy_ssh_alias_extend` returns 1 so `build_ssh_mounts_and_validate`
   returns 1. In the parse loop `arg=$(ccy_ssh_alias key "$arg") || exit 1` stops at once. With `_ccy-ssh-alias` missing,
   `ccy_ssh_alias` prints an error and returns 1, so the launch stops (ssh-alias.bash:10-13); there is no path that ignores the
   alias when `CCY_SSH_ALIASES` is non-empty. An alias is never dropped: Compose resolves every entry. Agent forwarding: a key
   forwarded by the agent filter or `SSH_AGENT_SENTINEL` is passed empty in its position, so an alias that resolves to that
   key gets `ErrNotMounted` and the launch stops. Positions line up because `mounted` keeps one entry per SSH_KEYS entry. Duplicates (the same key via
   `--ssh-key` and an alias) map to the first position; both are mounted.
5. Other. The `ssh -G` stderr is echoed in the refusal message (resolve.go:61): host-controlled text printed to the user's terminal, acceptable.
   `exists` uses `os.Stat` (follows symlinks, regular files only), matching what the later `-f` check and the mount do. Entrypoint decodes the stanza
   with `>>` and prints only its first line. The help text indentation of `--ssh-agent` changed by one column (cosmetic).

## Sound

- No injection into ssh arguments, config lines, pins or environment from alias name, hostname, key path (F3 aside).
- Keys mounted `:ro`; SELinux copy is private and read-only in the container.
- Collision refusal (name case-insensitive, key identity) and project-alias collision.
- Fail-closed on every error and on the missing helper; the restore replay passes the value (registry/restore.go).
- Pins deduplicated, GitHub-only, accepted by cmd/ccy-pin-host-keys; a second run changes nothing (`Pin` skips held lines).

# lts-agentic-ccy

<img src="assets/branding/agentic-favicon.svg" width="48" alt="lts-agentic">

ccy ("Claude Code YOLO") runs Claude Code agents in rootless Podman containers, one sandbox per
session, with a network policy, a session registry, restore across a reboot and agent teams on the
teamchat bus. This repository is ccy's own home: the launcher, its Go commands (sessions,
registry, restore, conversation, transcript, ccy-teams, ccc, cc and the freeze tools), the container
image sources, the supervisor plugins and ccy's documentation.

## Status

ccy now lives here. The code was imported from
[fedora-desktop](https://github.com/LongTermSupport/fedora-desktop) as one clean commit that names
the fedora-desktop commit it was taken from; the work since is planned in
[CLAUDE/Plan/00001-ccy-extraction/PLAN.md](CLAUDE/Plan/00001-ccy-extraction/PLAN.md). Releases are
tagged `vX.Y.Z` and published with checksums and a signature (see Install and upgrade).

## Install and upgrade

A host installs ccy from a release, never from a checkout. Each release
(`https://github.com/LongTermSupport/lts-agentic-ccy/releases/tag/vX.Y.Z`) carries:

- one static binary per command, named `<command>-linux-<arch>` with `<arch>` `amd64` or `arm64`
  (`claude-yolo`, `ccy-start-claude`, `ccy-sessions`, `ccy-teams`, `ccc`, `cc-claude`, `cc-token`
  and the others under `cmd/`); each answers `--version` with the release tag;
- the QA commands of the `qa` module (`qa-bash-limits`, `qa-builder-context`, `qa-command-class`,
  `qa-doc-links`, `qa-image-version-bump`, `qa-lxc-attach-streams`, `qa-nokill-containerwatch`),
  built the same way
  and named the same way, so a repository can run the same checks without a checkout of this one;
- `ccy-<version>.tar.gz`: `files/` and `docs/` of the tagged commit (the image sources, the bash
  launcher, the plugins), `<version>` being the tag without its `v`;
- `ccy-manifest.json`: the versions, the source commit, the lib files, where each command is
  installed, and each tarball file's digest and place (`internal/releasemanifest` defines it);
- `sha256sums.txt` over every other file, and `sha256sums.txt.sig`, its SSH signature in the
  namespace `file`, made with the release key.

A release is made only from a tag signed by a key in
[release-tag-signers](release-tag-signers); a key is added there only by a reviewed change. The
release reads that file as `main` holds it, so a key removed there signs no further release, on
any commit.

Verify a download before installing it. The release key's public half is the file
[release-signers](release-signers) of this repository; take it from a checkout of the tag you
trust, or from a copy you pinned earlier, not from the download itself:

```bash
version=v0.1.0
gh release download "$version" -R LongTermSupport/lts-agentic-ccy -D ccy-release
cd ccy-release
sha256sum --check sha256sums.txt
ssh-keygen -Y verify -f /path/to/release-signers -I release -n file \
  -s sha256sums.txt.sig < sha256sums.txt
```

`sha256sum --check` must report every file `OK`, and `ssh-keygen` must print `Good "file" signature for release`. Install the binaries for the host's architecture and the tarball's
`files/` where the launcher expects them; an upgrade is the same with a newer tag, and the
`--version` of each command says which release is installed.
[docs/release-files.md](docs/release-files.md) says how to take one file from a release, and how to
verify an install or a kept copy.

An installer that runs unattended (fedora-desktop's plays are one) does not trust a download: it
pins the version and the sha256 of each asset it installs, in a commit that is reviewed, downloads
the asset for the target's architecture, and refuses it unless its sha256 is the pinned one. The
signature is checked when the pins are chosen, as above, so the pins are the integrity proof at
install time. Moving to a new release is a new pin in a new commit. The image is rebuilt from the
tarball's `files/var/local/claude-yolo` (`ccy --rebuild`), and sessions started after the rebuild
use it.

## Related repositories

- [lts-agentic-go-kit](https://github.com/LongTermSupport/lts-agentic-go-kit): the shared Go
  leaves ccy imports.
- [lts-agentic-teamchat](https://github.com/LongTermSupport/lts-agentic-teamchat): the agent-team
  bus ccy-teams drives.
- [go-qa-ci](https://github.com/LongTermSupport/go-qa-ci): the QA and CI toolchain every gate
  here runs.

## Development

The Go module is `github.com/LongTermSupport/lts-agentic-ccy`. The QA gate is go-qa-ci's `go-qa`,
pinned by the `tool` directive of `qa/go.mod` and configured by `qa/go-qa.toml`:

```bash
go -C qa tool go-qa --root .. run --no-fix
```

Work is pushed to a `ci/<topic>` branch; `main` moves only to a signed merge commit CI passed. Agent rules are in
[CLAUDE.md](CLAUDE.md).

## Licence

MIT, see [LICENSE](LICENSE).

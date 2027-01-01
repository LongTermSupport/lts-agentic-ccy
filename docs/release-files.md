# Files from a release

A file of ccy is taken from a release at the version you pin, not copied from a checkout or from
another repository. An install, all four of its directories together, is checked against that
release; a single file kept on its own has no check here.

`version` is the release tag you pin, such as `v0.1.0`. In an empty directory, download the release,
and take `release-signers` from a checkout of the tag you trust (the [README](../README.md) says how
a release is signed):

```bash
gh release download "$version" -R LongTermSupport/lts-agentic-ccy -D ccy-release
```

## Take a file

`SIGNERS` is the absolute path of `release-signers`, and `FILE` the file's path in the tarball, such
as `files/var/local/claude-code/cc`. The file is written at that path below the current directory,
over anything already there.

<!-- tested: take -->

```bash
tarball="ccy-${version#v}.tar.gz"
(cd ccy-release &&
  ssh-keygen -Y verify -f "$SIGNERS" -I release -n file -s sha256sums.txt.sig <sha256sums.txt &&
  awk -v name="$tarball" '$2 == name' sha256sums.txt | sha256sum --check --strict -) &&
  tar -xzf "ccy-release/$tarball" "$FILE"
```

## Verify an install

`ccy-verify-release` is one of the release's commands. Use the installed one, or the download's
`ccy-verify-release-linux-<arch>` once it checks out against the signed sums as the tarball does
above: `chmod u+x` it and call it by its path. It compares the contents of the four directories an install holds, not file modes. `ARCH` is
`amd64` or `arm64`.

<!-- tested: verify -->

```bash
ccy-verify-release --sums ccy-release/sha256sums.txt --signature ccy-release/sha256sums.txt.sig \
  --signers "$SIGNERS" --manifest ccy-release/ccy-manifest.json --arch "$ARCH" \
  --dir user-bin="$USER_BIN" --dir launcher-lib="$LAUNCHER_LIB" \
  --dir cc-lib="$CC_LIB" --dir image-context="$IMAGE_CONTEXT"
```

It exits 0 when nothing differs, 1 when something does, naming each difference, 2 when the release
cannot be compared with, 64 for a usage error and 74 when the report cannot be written. It names the
version of the release it compared with; check that it is your `version`, since an older release
checked against its own assets also passes.

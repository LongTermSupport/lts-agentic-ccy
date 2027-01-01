# Files from a release

A file of ccy is taken from a release at the version you pin, not copied from a checkout or from
another repository. A copy you have to keep is checked against that release.

Download the release, and take `release-signers` from a checkout of the tag you trust (the
[README](../README.md) says how a release is signed):

```bash
gh release download "$version" -R LongTermSupport/lts-agentic-ccy -D ccy-release
```

## Take a file

`SIGNERS` is the absolute path of `release-signers`, and `FILE` the file's path in the tarball, such
as `files/var/local/claude-code/cc`.

<!-- tested: take -->

```bash
(cd ccy-release &&
  ssh-keygen -Y verify -f "$SIGNERS" -I release -n file -s sha256sums.txt.sig <sha256sums.txt &&
  sha256sum --check --ignore-missing sha256sums.txt) &&
  tar -xzf ccy-release/ccy-*.tar.gz "$FILE"
```

## Verify an install or a kept copy

`ccy-verify-release` is one of the release's commands. It compares the contents of the four
directories an install holds, not file modes. `ARCH` is `amd64` or `arm64`.

<!-- tested: verify -->

```bash
ccy-verify-release --sums ccy-release/sha256sums.txt --signature ccy-release/sha256sums.txt.sig \
  --signers "$SIGNERS" --manifest ccy-release/ccy-manifest.json --arch "$ARCH" \
  --dir user-bin="$USER_BIN" --dir launcher-lib="$LAUNCHER_LIB" \
  --dir cc-lib="$CC_LIB" --dir image-context="$IMAGE_CONTEXT"
```

It exits 0 when nothing differs, 1 when something does, naming each difference, and 2 when the
release cannot be compared with.

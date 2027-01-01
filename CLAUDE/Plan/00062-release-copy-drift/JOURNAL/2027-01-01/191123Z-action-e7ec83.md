## 19:11 · action · —

Task 2.2: `ccy-verify-release` compares the directories of an install with a signed release
(`internal/releaseverify`). It takes the checksums, their signature, the caller's own signers file,
the manifest, the architecture and one `--dir class=directory` per installed class; image and
uninstalled commands are never compared, and a gate command only when its directory is given. File
modes are not compared: the manifest carries none. Not yet run against a published release; the
documentation and that run are Task 4.1.

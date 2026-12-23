## 06:01 · decision · —

Review found two spellings that still listed a live container: an engine option before the
subcommand (`podman --remote attach X`), and `--latest`.

The scan now reads its own way, `sessprobe.TerminalClients`, and `clientOf` is left as the
sessions picker had it. It needs no list of the engine's options: every word after `start` or
`attach` that is not a flag counts, because a false "attended" only withholds an offer, while a
missed client gets a live container stopped.

`--latest` cannot be resolved afterwards, since a newer container may exist by then, so the scan
lists nothing and says why on stderr. It does not fail: a failed scan stops the launch.

`podman exec` is still not a client of the container's terminal.

# The copies of release files

Launcher and library paths are under `files/var/local/claude-yolo/`.

| Copy                                                    | Made by                                                  | Kept current by                                                                      | Owned whole               |
| ------------------------------------------------------- | -------------------------------------------------------- | ------------------------------------------------------------------------------------ | ------------------------- |
| Build context files to image                            | `Dockerfile:210`, `:541-542`, `:635`, `:644`             | built from the release; version bump gate (`qa/imagebump/imagebump.go:23`)           | in the image              |
| Guide, custom-Dockerfile notes, startup text to image   | `Dockerfile:671`, `:675-676`                             | as above                                                                             | in the image              |
| Skills, optional components, supervisor and LSP plugins | `Dockerfile:689`, `:708`, `:720`, `:790`                 | as above                                                                             | in the image              |
| Go built for the image                                  | `Dockerfile:650-667`, `:709`                             | built from the commit in `source-commit` (`lib/common.bash:852`); version bump gate  | in the image              |
| Image to a running session                              | session start                                            | neither: nothing reports an older image                                              | not a directory           |
| Skills into the session state                           | `internal/ccystart/imageitems.go`                        | shipped files replaced at every start; a recorded, unchanged dropped file is removed | each file the image ships |
| child-claude skill, when the mode is on, and command    | `internal/ccystart/imageitems.go`, `entrypoint.sh`       | as above (the command is a link into the image)                                      | the skill directory       |
| PHPantom plugin into the session state                  | `internal/ccystart/imageitems.go`                        | replaced at every start                                                              | the plugin directory      |
| Release binaries and tarball `files/` onto a host       | an installer outside this repository (`README.md:60-66`) | digests checked at download; neither afterwards                                      | not settled here          |
| The same inside an LXC container                        | an install made once (issue 60)                          | neither                                                                              | not settled here          |
| Files or commands kept in other repositories            | by hand                                                  | neither                                                                              | no                        |

The image is rebuilt when the container version the launcher requires (`claude-yolo:115`) or the
hash of its build context (`internal/imagecontext`: the Dockerfile and every file it copies)
differs from what the image carries. The version bump gate (`qa/imagebump/copies.go`) reads the
same copy list, and requires a new container version when a file the Dockerfile copies has changed
since the last release. The build context is assembled from
`files/var/local/claude-yolo/` and `files/opt/claude-yolo/`, and the gate looks in both.

On a host the release owns the library directory whole: the launcher hashes every file in it
(`claude-yolo:133-146`). The other install directories are chosen by the installer and may hold
other files; the manifest's `owned` key names the one owned whole.

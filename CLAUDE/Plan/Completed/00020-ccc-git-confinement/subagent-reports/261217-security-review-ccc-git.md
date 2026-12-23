# Security review: branch ci/ccc-git-confine (issue 213)

Reviewed `git diff origin/main...ci/ccc-git-confine`, the kit's gitx v0.4.1 (`harden.go`, `repo.go`,
`local.go`), `internal/ccc/folder.go`, `app.go`, `run.go`. No podman on the review host, so the
mount behaviour (finding 3, question 1) is from reading and from podman's documented behaviour, not
from a run. Everything marked "run" below was run with git 2.47.3 and the kit's gitx.

## Findings, ranked

### 1. HIGH (test claim): the programs test passes vacuously; it proves a refusal, not the pinning

`internal/ccc/gitconfine_test.go:99-108` (`plantPrograms`) plants `core.sshCommand = <script>` in the
same config as `core.fsmonitor`, `core.pager`, `core.editor`, `core.hooksPath` and the hooks.
`TestPlantedHooksAndProgramsDoNotRunInTheSnapshot` (line 133) then calls `snapshot` and ignores its
error (`err` is only printed on failure).

`snapshot` calls `git.Dirty` (`app.go:206`), which calls `checkedRunIn` -> `checked` -> `trustedSSH`
(`harden.go:324-343`). A repository `core.sshCommand` that is not the per-account `ssh -F /dev/null ...`
shape is refused with `ErrRepositoryProgram` before any git verb runs. Run:

```
Dirty error with core.sshCommand planted: the checkout's own git config names a program: ...
sets core.sshCommand to "/tmp/x.sh" (its local config); ...
```

So `status`, `add` and `commit` never start; the hooks, fsmonitor, pager, editor and hooksPath plants
are never exercised. The test would still pass if the hardening (`harden.go:57-102`) were deleted
outright. The changelog sentence "a real-git test now shows each plant is inert through ccc's own
snapshot" (docs/ccy-changelog.md, 0.1.45) is therefore not what the test shows.

Fix: one test per plant, each with its own tampered folder, and assert both that the marker is absent
and that `snapshot` returned nil and `session-work.txt` is in `HEAD` (so git really ran). Keep
`core.sshCommand` in its own test that asserts `errors.Is(err, gitx.ErrRepositoryProgram)`. Give each
plant a control (the plain-git control at line 113 only proves that "some" plant runs: it passes if
only the hooks run). Make the control run `status` as well, since fsmonitor fires on status.

### 2. MEDIUM (test claim): the worktree and gitfile tests lack controls; the gitfile assertion is loose

- `TestAPlantedWorktreeDoesNotCommitAnotherFolder` (line 139): the check is a negative on `HEAD`'s
  tree. It would fail without the pinning (a plain git would commit `private.txt`), so it is not
  vacuous in that direction, but no control proves it (the control at line 113 only covers programs),
  and it does not assert that the snapshot committed `session-work.txt`. A snapshot that errors for
  an unrelated reason passes it. Add the control (plain git add/commit with the same config must
  commit `private.txt`) and assert the positive.
- `TestAGitfileNamingAnotherRepositoryIsNotFollowed` (line 165): the refusal is real (run: "the
  checkout's .git points somewhere else ... not a linked worktree git made", from `repoAt`/`linkedGitDir`,
  `repo.go:264-345`), but the test only asserts `err != nil`. Any error (for example a missing git
  identity) satisfies it, and the `refs/heads` check is empty whenever the commit fails for any reason.
  Assert `errors.Is(err, gitx.ErrRepositoryRedirect)`. The control (plain add and commit in the
  gitfile folder commits into `elsewhere`) is run and works under an ambient identity, so add it.
- None of the tests exercises the read-only bind. `gitmount_test.go` only checks the argv string and
  that the second `--volume` comes after the first. The property the changelog claims ("the session
  cannot rewrite `.git`") has no test.

Fix: an integration test, gated on podman being present and failing loudly (not skipping) when
absent, that runs `podman run --volume F:/workspace:z --volume F/.git:/workspace/.git:ro,z` and
asserts `touch /workspace/.git/x`, `rm /workspace/.git/HEAD` and `mv /workspace/.git /workspace/g`
fail, and that `/workspace/other` can still be written.

### 3. MEDIUM: nothing checks `.git` before the session starts; podman follows a symlinked `.git` and relabels its target

`prepareFolder` (`folder.go:79-83`) only `Lstat`s `.git` (`exists`) and returns when anything is
there. The first gitx check of the folder is `snapshot`, after the session. `sessionArgs` then hands
podman `<folder>/.git` as a bind source. If `.git` is a symlink (left by a session of an older ccc,
which could write it, or by the user), podman resolves it and binds the target, and the `:z`
relabels the target tree recursively with the shared container label. Failing input: `~/CCC/.git`
-> `/home/<user>/.ssh` (or any host directory); the next `ccc` run starts the session with that
directory mounted read-only at `/workspace/.git`, so the agent reads it. gitx would refuse the
symlink (`repoAt`, `repo.go:283`) but only after the session. (Podman's symlink resolution of a
`--volume` source is from its documented behaviour; not run here.)

A `.git` gitfile is the same class: the file is bound read-only, which is harmless to the host, but
nothing refuses it before the session either. A `.git` directory that holds symlinks is not a
problem: they resolve inside the container.

Fix: before `Guard.Run`, require `.git` to be a real directory and run the gitx check
(for example `git.Dirty`, which runs `within`/`exactly`, `linkFreeGitDir` and `checked`), so a
tampered folder is refused before it is mounted, not reported after. Do it in `prepareFolder` for the
`present` branch instead of `return err`. With the bind in place a session can no longer create the
symlink in the same run, so this is mostly legacy and user-made state, hence medium.

### 4. MEDIUM: a nested repository in the folder is committed as a gitlink, then every later snapshot is refused; a gitfile inside leaks a commit id

`noGitlinks` (`local.go:71-84`) reads only the index, before `add`. A directory with its own `.git`
that is not yet in the index passes it, and `git add --all` stages it as a gitlink (mode 160000). Run
with plain git 2.47.3 and the same status flags as `Dirty`:

```
status:   ?? nested/                (no nested program ran)
add:      warning: adding embedded git repository: nested
ls-files: 160000 dcb457d... 0	nested
```

No nested hook or fsmonitor ran on that first `add` and `commit` (marks directory empty). The
second `add` (index now holds the gitlink) did start the nested repository's `core.fsmonitor`
(`fsm.ran` appeared). That is exactly what `noGitlinks` exists to stop, and it does stop it from the
next ccc snapshot on. Consequences:

- Code execution on the host: not through ccc's own gitx calls. But the user's own interactive `git add`/`git status -s` in `~/CCC` after a session that planted a nested repo with a hostile config
  would run it (the second `add` above). This is outside gitx, but ccc's snapshot is what put the
  gitlink in the index, and the guide/changelog do not warn.
- Availability: after one session creates `sub/.git`, every later `ccc` run fails in `snapshot`
  with `ErrRepositoryProgram` ("holds the submodule ..."). The folder is never snapshotted again
  until the user edits the index by hand. Not fixed by the read-only `.git` (the gitlink is made by
  the host's `add`).
- Information: `sub/.git` as a gitfile `gitdir: /home/<user>/other-repo/.git` was staged as a gitlink
  carrying that repository's `HEAD` commit id (run: gitlink `4a2f76c...` equals the victim's
  `rev-parse HEAD`). Commit id only, no content; it lands in a repository the container reads.

Fix (in the kit, since ccc cannot see it): make `CommitAll` scan the work tree for nested `.git`
entries before `add` (`git ls-files --others --directory` with `--exclude-standard` shows nested
repositories as `dir/`; or walk and `Lstat` for `.git` below the root) and refuse with
`ErrRepositoryProgram`, as it does for an indexed gitlink. Alternatively stage with
`git add --all -- ':!<nested>'` or `git -c core.safecrlf=...` is not available; a pre-add refusal is
simplest. Also in `Dirty`, refuse the same way, since a nested repository is what the next `add`
will turn into a gitlink.

### 5. LOW: the session is not told `.git` is read-only; the agent's git writes fail inside the container

The agent's `git add`, `git commit`, `git checkout`, `git branch` need to write `.git`
(`index.lock`, refs, objects) and now fail with "Read-only file system". `git status` and `git log`
work (status's opportunistic index refresh just fails quietly). The guide text (`folder.go:56-62`)
says only that the session "is saved as a snapshot ... when it ends", does not say git writes fail,
and is written only for a new folder (`writeIfMissing`), so existing folders never get any text. An
agent will see the error and may work around it (`git init` elsewhere, `GIT_DIR=/tmp/x`), burning
turns, or tell a non-technical user it is broken. The changelog (docs/ccy-changelog.md) does state
that `git add` and `git commit` fail in a session and that ccc commits at the end, so the user is
told in release notes, not in the product. I did not find anything else in ccc's session code
(`run.go`, `folder.go`, `app.go`) that writes `.git` inside the container; the entrypoint is `tini`
directly and the state directory is a separate mount, so a global gitconfig lives there. I did not
re-grep `files/` for in-container git use (the guard blocked that command), so confirm that nothing
the image runs on start writes `/workspace/.git`.

Fix: add a sentence to `guideText` ("git history is kept by ccc; .git is read-only in the session,
so do not commit; ccc commits when the session ends") and write it into an existing folder's guide
too (an appended managed block, or a second guide file), and print one line at session start.

### 6. LOW: the bind has no `--userns`/capability evidence in the argv; the read-only flag is only as strong as the container's lack of `CAP_SYS_ADMIN`

`sessionArgs` (`run.go:51-86`) sets no `--cap-drop`, `--security-opt` or `--read-only`; it depends on
`s.Limits.Run` and podman defaults. Under rootless podman's default capability set (no
`CAP_SYS_ADMIN`, default seccomp denying `mount`) the agent cannot remount `.git` read-write. A
future `--privileged`, `--cap-add SYS_ADMIN` or `--security-opt seccomp=unconfined` in ccy's limit
set would silently defeat the bind. Fix: the new integration test (finding 2) catches it, and
`sessionArgs` should have a test that no such flag is present.

### 7. INFO: residual unchecked races and ranges, unchanged by the branch

- `gitx` documents its own filter-driver check as a read before git's own read (`harden.go:28-39`);
  the bind closes that window for `.git/config`, `.git/info/attributes` and the index. It does not
  close a window where the container is still running when `snapshot` runs. `Guard.Run`
  (`app.go:186`) is assumed to return only after the container has exited; I did not read `Guard`.
- The container's files in the work tree are the session's: a huge or deep tree is a time and disk
  cost on the host (`git add --all`), not a code path.

## Answers to the questions

### 1. Does the read-only bind take effect?

- Order: it does not depend on the order. Podman (libpod) sorts user mounts by destination path
  before mounting, so `/workspace/.git` is mounted after `/workspace` whatever the argument order,
  and the order chosen here (folder first) is also the one that works by naive argument order. The
  test at `gitmount_test.go:34` asserts a property podman guarantees anyway; harmless. (From
  memory of libpod's mount ordering; not run.)
- `:z` on both: `:z` relabels the source recursively with the shared container label. The folder
  mount already relabelled `.git` with the same label, so the second relabel is idempotent and
  does not change which files are labelled. `:ro` is a mount flag on the bind; a bind mount at
  `/workspace/.git` makes `.git` a mount point inside the container, so it cannot be renamed or
  removed (`EBUSY`) and the first mount does not hide it, the second hides the first's `.git`.
  It cannot make `.git` writable: the folder's rw mount stays rw for everything else, and a path
  under a ro bind is ro.
- Not covered: `.git` as a symlink (finding 3) and a gitfile. A gitfile is a regular file: podman
  binds it ro (works), the container then cannot rewrite the gitfile; gitx separately accepts only
  a gitfile that is a git-made linked worktree (`repo.go:287-345`) and refuses everything else, but
  only at snapshot time, not in `prepareFolder`.

### 2. What can the session still write that the host's git reads, with `.git` read-only?

| Residual                                    | Reaches a program                                                                                                                                                                                                                                                                                                                                                                                                      | Reads or commits outside the folder                                 |
| ------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------- |
| `.gitattributes` / `.gitignore` in the tree | No. A `filter=x` attribute needs `filter.x.clean/smudge/process` config; the config is `.git/config` (now ro) and gitx's `checked` refuses a repository config that names one (`programKey`, `harden.go:264-286`). With no config, an attribute starts nothing. `diff=`/`merge=` drivers are never reached by status/add/commit. Built-in attributes (`text`, `eol`, `ident`, `working-tree-encoding`) run in-process. | No. `.gitignore`/`.gitattributes` symlinks are not followed by git. |
| `.gitmodules`                               | Only used when the index has a gitlink.                                                                                                                                                                                                                                                                                                                                                                                | No.                                                                 |
| Nested repository (not in the index)        | Not by the first `add`/`commit` (run, finding 4). By a later `add` once it is a gitlink: refused by `noGitlinks`. By the user's own git: yes.                                                                                                                                                                                                                                                                          | A nested gitfile leaks the target's HEAD commit id (finding 4).     |
| Symlinks in the tree                        | `git add --all` stores the link text as a blob (mode 120000) and does not follow it; a path beyond a symlink is refused (run: "pathspec 'etclink/hostname' is beyond a symbolic link").                                                                                                                                                                                                                                | No read of the target.                                              |
| The index                                   | Closed by the bind (the container cannot write `.git/index`); before the bind a session could plant a gitlink, which `noGitlinks` reads before `add` (a race the bind closes).                                                                                                                                                                                                                                         | -                                                                   |
| Work tree file content / names              | Not programs. A filename starting with `-` or containing newlines is passed to git by `add --all` internally, not via argv.                                                                                                                                                                                                                                                                                            | No.                                                                 |

So, with `.git` read-only and gitx pinning, I found no path that runs session code or reads outside
the folder through ccc's own git calls. The nested-repository case is the residual that matters
(availability, a commit-id leak, and the user's own later git).

### 3. Does the test file prove what it claims?

Not as claimed; see findings 1 and 2. The control shows the plants run under a plain git, but the
protected-run test never reaches them (refused at `core.sshCommand`), the worktree and gitfile tests
have no control, and nothing tests the read-only bind itself.

### 4. Behaviour risk of the bind

Finding 5. Only the agent's git writes break; ccc's own snapshot runs on the host and is not
affected. The user is told in the changelog, the agent and the guide are not.

### 5. Anything else

- `prepareFolder` creates the repository with `InitRepo`, which the test notes (`gitconfine_test.go:42-45`)
  fails under git 2.47: "gitx's own git init of a folder that has no .git yet fails under git 2.47
  (it pins GIT_DIR as <folder>/.git/., which git cannot create)". That is a kit bug that breaks a
  first ccc run on the installed git version; the test works around it by making the repository with
  plain git instead of covering it. It deserves its own issue, and a test that the real
  `prepareFolder` creates a folder on this git (that is the very path a new user takes).
- The new version number 0.1.45 and the changelog ride in the same change; the changelog says the
  tests "show each plant is inert", which finding 1 refutes. Fix the wording with the tests.

## Checked and found sound

- gitx pins `GIT_DIR`, `GIT_COMMON_DIR`, `GIT_WORK_TREE` with a trailing `/.` and `core.worktree`
  and `core.bare` at command scope (`harden.go:197-233`, `repo.go:73-88`); `repoAt` refuses a
  symlinked `.git` and any gitfile that is not a git-made linked worktree; `linkFreeGitDir` refuses
  links, `commondir` and `alternates` inside `.git`. Run: a gitfile naming another repository is
  refused with `ErrRepositoryRedirect`.
- Hardening covers `core.fsmonitor`, `core.hooksPath`, `core.pager`, `core.editor`,
  `core.alternateRefsCommand`, the signing programs, `gc.auto`, submodule recursion and the
  protocols; `core.sshCommand`, `filter.*.clean/smudge/process`, `diff.*.command/textconv`,
  `diff.external`, `merge.*.driver`, `core.gitProxy` are refused when set in repository scope,
  includes followed (`--includes`, scope kept).
- The commit uses `--message` so `commit.template` is ignored; symlinks in the tree are stored, not
  followed.
- Mount ordering and `:z` on both mounts are consistent (question 1).
- `core.sshCommand` is refused for any non-per-account value; the per-account regexes
  (`harden.go:345-392`) allow no program-running `-o` option.

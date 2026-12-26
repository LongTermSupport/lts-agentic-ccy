# Plan 00047: retire dead bash functions

**Status**: Complete
**Created**: 2026-12-26
**Owner**: dev
**Priority**: Medium

## Overview

Go replaced several jobs the bash libraries did, and the functions that did them are still there.
Nothing but their own tests runs them, so a reader takes them for behaviour ccy has.

They are removed with the tests that only drive them, and a QA check fails on a bash function that
nothing outside tests calls.

## Candidates

Found by searching the tracked files for each defined name (static reading, not run).

| Function                          | Library            | References outside tests                  |
| --------------------------------- | ------------------ | ----------------------------------------- |
| `ccy_registry_resume_id`          | `session-registry` | none                                      |
| `ccy_restore_going_state`         | `session-registry` | none                                      |
| `ccy_restore_manifest_update`     | `session-registry` | none                                      |
| `ccy_transcript_compacted_since`  | `session-registry` | none                                      |
| `ccy_transcript_context_tokens`   | `session-registry` | none                                      |
| `ccy_transcript_dir`              | `session-registry` | none                                      |
| `ccy_transcript_took_input_since` | `session-registry` | none                                      |
| `ccy_known_prompts`               | `common-pure`      | a comment in Go and one in another script |

`ccy_known_prompts` is what the tests compare the Go prompt list and the launcher's prompts
against, so removing it moves that contract to Go first.

## Goals

- Every bash function in the tracked files has a caller outside tests.
- QA fails on one that does not.
- Each behaviour a removed test held, and ccy still has, is held by a test of the Go code.

## Non-Goals

- Porting bash that is still called.

## Tasks

### Phase 1: the check

- [x] ✅ **Task 1.1**: tests for the check on fixture text, seen red
- [x] ✅ **Task 1.2**: the check, seen red on the repository; it also names helpers that only a
  dead function calls

### Phase 2: the removal

- [x] ✅ **Task 2.1**: for each removed test case, name the Go test that holds the behaviour, or
  write it
- [x] ✅ **Task 2.2**: remove the functions and their tests; correct the comments that name them
- [x] ✅ **Task 2.3**: move the prompt contract to Go and remove `ccy_known_prompts`

### Phase 3: the gate names a missing tool

- [x] ✅ **Task 3.1**: the gate checks that the tools the tests need are on PATH before the test
  stage and fails at once naming the missing one. Its two repository tests were each seen red on a
  planted fault: a tool dropped from the list, and a run condition on the stage.

## Notes

- The `CCY_PROMPT_*` constants are exported because other files read them, so shellcheck reports
  them as unused in the file that defines them.
- One comment in `lib/common-pure.bash` above `ccy_prompt_refuse` still names
  `ccy_known_prompts`. It is corrected with the next change to that library, which needs a release.

## Before a push

Every stage CI's go-qa job runs, from the repository root:
`GOFLAGS=-p=4 go -C qa tool go-qa --root .. run --no-fix`

## Success Criteria

- [x] The check is green on the repository and red on a function nothing calls.
- [x] The gate passes.

## Delivery & Milestones

- Phases 1 and 2 delivered in b39539831 (v0.1.92).
- Phase 3 delivered in 78bd25569.

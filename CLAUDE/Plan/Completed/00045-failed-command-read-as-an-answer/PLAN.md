# Plan 00045: failed command read as an answer

**Status**: Complete
**Created**: 2026-12-25
**Owner**: dev
**Priority**: Medium

## Overview

A command's answer is taken only from a run that ended by itself. The kit's rule
`project_exit_answer` holds this for every reader of a command's exit status; ccy runs that rule
itself rather than writing a second one.

## Goals

- The kit's rule is blocking in ccy's gate and reports nothing.
- A run that could not give an answer is reported as itself.

## Non-Goals

- A rule of ccy's own for the same class.
- Any change to the kit's rule.

## Tasks

### Phase 1: each place the rule reports

- [x] ✅ **Task 1.1**: register `rules.ExitAnswer` from the kit's `qa` module in `qa/rules`. On
  branch `ci/exit-answer-rule`; it brings go-qa-ci v0.14.0, which scans hidden folders, and the
  gate must be green there before it lands. Landed in merge `050b547cf`: registered at
  `qa/rules/table.go:51`, go-qa-ci v0.14.0 at `qa/go.mod:11`.
- [x] ✅ **Task 1.2**: each reported place decides the case, each with a test that was red.

### Phase 2: what the rule does not judge

- [x] ✅ **Task 2.1**: a failure turned into a message without reading the status. The known
  place is the supervisor syntax probe: only the interpreter's own verdict says the file does
  not parse. Fixed with a test first; no rule of ccy's own.
- [x] ✅ **Task 2.2**: the kit now carries `project_exit_folded_to_absence`, with every case of
  ccy's copy and more. With Task 1.1, take the kit's and delete ccy's. Landed in merge
  `050b547cf`: `kitrules.ExitFoldedToAbsence` at `qa/rules/table.go:51`, its cases in the kit;
  `qa/rules` holds no copy.

## Success Criteria

- [x] The rule is blocking and reports nothing, with no exemption. Red at 21 places before the
  fixes (run `51815411537`, `qa/rules/table.go:51`), passing over the whole repository in the
  full run on release tag `v0.1.116` (run `52251884826`); `qa/record.toml` holds no exception.
- [x] A second seat has reviewed the fixes: the production code of `ccde125fd`, not the tests'
  bodies or their red runs.

## Delivery & Milestones

- Plan written.
- Delivered: the fixes in `ccde125fd`, the blocking rule in merge `050b547cf`.

# Plan 00057: temporary files created exclusively

**Status**: Not Started
**Created**: 2026-12-29
**Owner**: dev
**Priority**: Medium

## Overview

A temporary file the repository's code creates is created exclusively: the call that makes it
makes a new file of its own or fails. This plan holds that for every language the repository
carries, as a blocking rule, by the route of CLAUDE.md's "Defence Before Fix": the rule first,
seen to fail, then a sweep of the whole repository, then the rule in QA.

## Goals

- A blocking rule in QA that holds the property for Go, shell and Python code.
- Every instance the rule finds is brought to the property.

## Non-Goals

- Changing where temporary files are kept or how long they live.

## Tasks

### Phase 1: the rule

- [ ] ⬜ **Task 1.1**: state the class and write the detector for each language, proved against a
  fixture that breaks it. A form no detector can express is named here.

### Phase 2: the sweep

- [ ] ⬜ **Task 2.1**: run the rule over the whole repository and bring every finding to the
  property, tests first.

### Phase 3: blocking

- [ ] ⬜ **Task 3.1**: make the rule blocking in the gate.

## Success Criteria

- [ ] The gate fails on a temporary file not created exclusively, shown by a fixture.
- [ ] The rule reports nothing on the repository.

## Delivery & Milestones

- Not delivered yet.

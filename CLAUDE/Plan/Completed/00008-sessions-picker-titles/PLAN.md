# Plan 00008: sessions picker titles

**Status**: Complete
**Created**: 2026-12-09
**Owner**: dev
**Priority**: Medium

## Overview

Issues 147 and 148. A card in the `ccy-sessions` picker is titled with the session's container
name, which for a seat in two teams joins the team, the project and the seat and then repeats
them: unreadable, and the part that tells seats apart is lost in the middle. And the Enter menu
does not open on "attach" when another terminal has the session, so an owner did not know which
key attaches.

## Goals

- A team seat's card is titled with its teams, each once, and its project, built from the
  session record's fields (its membership and its directory), never by trimming the container
  name. The full container name is in the Enter menu's heading, its detail view.
- The first entry of the Enter menu is attach, whether or not another terminal has the session.
- The picker's header says in one phrase what Enter and Ctrl-T each do.
- A test pins both.

## Non-Goals

- A new layout: the card layout of issue 59 is already in place (one fact a line, wrapped).

## Decisions

- A session with no team, or whose teams cannot be read, keeps its container name as title: it is
  short and it is the only thing that tells such sessions apart.
- Seat numbers stay out of the title (Plan 00265 R90): the role line under it names the seat's
  duty.
- When another terminal has the session, the first menu entry is "Attach it here" with the
  take-over's key and meaning, and the separate take-over entry is dropped, so attach is first in
  both states.

## Tasks

### Phase 1: titles and menu

- [x] ✅ **Task 1.1**: Tests first (title over the record fields: two teams, one team, no team,
  unreadable teams, a new naming shape; the menu's first entry in both states; the header), red on
  main, then the change and the goldens.
- [x] ✅ **Task 1.2**: Gate, CI green, main fast-forward; the issues closed saying the change
  ships in the next release.

## Success Criteria

- [x] The long seat's card title is short and readable at 60, 80 and 120 columns.
- [x] The menu's first entry attaches.

## Delivery & Milestones

- Delivered in 1906e19 (titles, menu, header, tests, goldens) and 5b27961 (formatting). It
  ships in the next release, which the coordinator cuts.
- Decision kept: the detached session's menu keeps its separate "Take it over here" entry after
  attach, because that entry is the Ctrl-T path that asks tmux, not the row, who holds the
  session; a plain attach refuses a session someone got to first.

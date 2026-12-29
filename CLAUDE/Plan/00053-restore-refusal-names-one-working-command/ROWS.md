# Plan 00053: rows for Task 1.2

A draft for the reviewer, before any code. Every row runs on a made-up session record,
conversation record and seat state.

## The choices

| Choice                                                                           | What it changes                           | What becomes accepted |
| -------------------------------------------------------------------------------- | ----------------------------------------- | --------------------- |
| A. `seats conversation <list> --set <id>`, the list as the session record has it | the refusal's text only, if row R1 passes | nothing new           |
| B. The launch's repair, `--teams <list> --resume <id> --rebind`                  | the refusal's text only, if row R1 passes | nothing new           |
| C. `retire-conversation` accepts the session's own name                          | what the command accepts                  | a refused state       |
| D. Name `forget`, saying it removes the session record                           | the refusal's text only                   | nothing new           |

Read from the code, nothing run:

- Today the refusal gives that command the team names alone, which are looked up in the seat
  records, and there are none. A list that names its seats is taken as given. A covers both
  launchers, and only a session record whose list names every seat.
- B covers seated ccy launches only: a host `cc` launch has no `--rebind`. With a team named
  alone, the launch picks the seat, which need not be the one the restore looks up.
- D cannot meet the plan's first goal, since it leaves no record to restore.

A is preferred. It is chosen only if row R1 passes on the code as it is.

## Rows for A or B

- **R1**: in the refused state, with no seat record, the named command is accepted, the session
  record is unchanged and the next restore starts the session on that conversation.
- **R2**: the refusal names that one command and no other.
- **R3**: run once for a ccy record and once for a host `cc` record, each with a numbered seat.
- **R4**: a refusal over a conversation under another session's name reads as before.
- **R5**: a session record whose list names a team alone: the refusal names no command that would
  be refused.

## Rows for C, if neither A nor B passes

`retire-conversation` moves the conversation record aside, beside itself; it touches no transcript
and no session record.

- **A1**, accepted: a session record that no longer reads that conversation record; the session
  record is kept.
- **S1**, refused: a session record that still reads it.
- **S2**, refused: the conversation has no transcript or cannot be read. This is new behaviour:
  today the command does not look.
- **S3**, refused: a record under another session's name, where that session has a session record.

Each condition gets a plant: the condition taken out turns its strict row red. The change is
listed for the owner as one that turns a refusal into an allow.

Open for the reviewer: the reviewer asked that a conversation recorded nowhere else stays refused.
In A1's state this record may be the only place that names it, so that twin could leave A1 with
nothing to accept. The transcript and the retired file both stay.

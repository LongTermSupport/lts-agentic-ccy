# Plan 00053: rows for Task 1.2

A draft for the reviewer, before any code. Every row runs on a made-up session record,
conversation record and seat state.

## The choices

| Choice                                                      | What it changes                           | What becomes accepted |
| ----------------------------------------------------------- | ----------------------------------------- | --------------------- |
| Name the launch's existing repair, `--resume <id> --rebind` | the refusal's text only, if row R1 passes | nothing new           |
| `retire-conversation` accepts the session's own name        | what the command accepts                  | a refused state       |
| Name `forget`, saying it removes the session record         | the refusal's text only                   | nothing new           |

The first is preferred: its command already exists, needs no seat name from the person and keeps
the session record. It is chosen only if row R1 passes on the code as it is.

## Rows for the first choice

- **R1**: in the refused state, with no seat record, the named command is accepted and the next
  restore starts the session on that conversation.
- **R2**: the refusal names that one command and no other.
- **R3**: a team name that resolves to no seat: the command needs no seat record.
- **R4**: a refusal over a conversation under another session's name reads as before.

## Rows for the second choice, if R1 fails

`retire-conversation` moves the conversation record aside, beside itself; it touches no transcript
and no session record.

- **A1**, accepted: a session record that no longer reads that conversation record; the session
  record is kept.
- **S1**, refused: a session record that still reads it.
- **S2**, refused: the conversation has no transcript or cannot be read.
- **S3**, refused: a record under another session's name, where that session has a session record.

Each condition gets a plant: the condition taken out turns its strict row red. The change is
listed for the owner as one that turns a refusal into an allow.

The third choice cannot meet the plan's first goal, since it leaves no record to restore. It is
kept here only to say why.

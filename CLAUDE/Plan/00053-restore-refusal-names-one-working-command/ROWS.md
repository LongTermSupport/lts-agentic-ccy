# Plan 00053: rows for Task 1.2

The reviewer chose A: the refusal's text changes and nothing newly becomes accepted. No code
before the reviewer's yes on these rows with R1 red in CI and the plants shown. Every row runs on
a made-up session record, conversation record and seat state.

## The choice

A is `ccy-teams seats conversation <list> --set <id>`, then the restore, with the list as the
session record has it. Today the refusal gives that command the team names alone, which are looked
up in the seat records, and there are none. A list that names its seats is taken as given (read
from the code, not run). It is chosen only if row R1 passes with the command as it is.

## Rows for A

- **R1**: in the refused state, with no seat record, the test runs the command the refusal names
  and asserts its exit and effect, that the session record is unchanged, and that the next restore
  starts the session on that conversation. Red first: today's text names a command that fails, so
  the half after that command is shown only once the text has changed.

- **R2**: the refusal names that one command and no other. Plant: the old command text put back.

- **R3**: R1 once for a ccy record and once for a host `cc` record, each with a numbered seat.

- **R4**: a refusal over a conversation under another session's name reads as before. A pin: it
  passes before and after, and proves nothing about the change.

- **R5**: a session record whose list names a team alone: the refusal names no command that would
  be refused. Plant: the command named for such a list.

- **R6**: a record whose list names a seat that does not exist: the refusal names no command that
  would be refused, or says what is missing.

- **R7**: a host `cc` record that ran below its checkout's top: the refusal names no command that
  would be refused, or says what is missing. Read from the code, A does not work there: the command
  takes the directory it is given as the checkout's top.

- **R8**: a conversation under another session's name, for a teamed record with no seat record:
  the command named is accepted, as in R1. The same text change covers it, and R4 stays a pin on
  what does not change.

Where a row lets the refusal name no command (R5, R6, R7), it must then say what is missing, on a
line naming the record. A text with no command and no reason fails the row.

## C, the fallback

`retire-conversation` accepts the session's own name. It is built only if A fails, and it turns a
refusal into an allow, so it is the owner's to decide. `retire-conversation` moves the
conversation record aside, beside itself; it touches no transcript and no session record.

- **A1**, accepted: a session record that no longer reads that conversation record.
- **S1**, refused: a session record that still reads it.
- **S2**, refused: the conversation has no transcript or cannot be read. New behaviour: today the
  command does not look.
- **S3**, refused: a record under another session's name, where that session has a session record.
- **K1**: after A1 the moved file holds the same bytes.
- **K2**: after A1 the transcript and the session record are unchanged.
- **K3**: moving the file back restores the earlier state.

Each condition gets a plant: taken out, its strict row turns red. If moving the record aside would
leave the restore no way to reach the conversation, that is a loss and C refuses it.

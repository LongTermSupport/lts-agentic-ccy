# Plan 00053: design and rows

The coordinator's ruling: the seats command also takes the session's name and reads the seats from
that session's record. Nothing here is built before the reviewer's yes and the coordinator's GO.

## Why the earlier choice stopped

Choice A printed the session record's seat list for a person to type. The blocking rule
`project_seat_number_text` refuses that: a person never types a seat number. The rule stands, with
no allowance and no rename around it (CI run 52501729506 is its red).

## What this is, and what stays

This is a new input form of an existing verb, so the change is no longer one of text only: something
newly becomes accepted. It sets nothing the seats form cannot set, and goes on the owner's list in
those words. The rows already red, which the reviewer passed (R1 to R8 as the tests of
`internal/teams/restorerefusal_test.go`), stay and hold for this form. The rows below are its own.

## The input form

```
ccy-teams seats conversation --session <name> --set <id>
```

- Run in the session's checkout, as the seats form is.
- It reads the session record of `<name>`, takes its `--teams` list, and then does exactly what
  `seats conversation <list> --set <id>` does with that list: the same checks, the same records
  written, the same answers. It sets nothing that form would not set.
- It takes no list beside `--session`, and no `--session` without `--set`.

It is refused, with a reason and nothing written, when there is no record of that name, when the
record is of another checkout than the one it is run in, when the record's list does not name
every seat, and for a `cc` record that ran below its checkout's top.

## The text the refusal prints

- Where the checkout's seat records give the record's own seats by team name (one record a team,
  the same seat): the command by team, as before. With two seats of a team recorded, the team's
  name picks none, and the next line applies.
- Otherwise: `in <dir>, ccy-teams seats conversation --session <name> --set <id>`, then the
  restore.
- Where neither would be accepted: a line that says what is missing, naming the record.
- No seat number in any of them.

A conversation under the session's own name gets that one remedy and no retire or declare line.

## Rows

Made-up records, conversations and seat state. Each change row is red by run id first.

| Row | It holds                                                                                          | Strict twin                                       |
| --- | ------------------------------------------------------------------------------------------------- | ------------------------------------------------- |
| E1  | the named command is accepted, the session record is unchanged, the restore resumes; ccy and `cc` | a name with no record is refused, nothing written |
| E2  | what it writes equals, byte for byte, what the seats form writes for that list                    | a record of another checkout is refused           |
| E3  | a record naming no seat is refused with a reason                                                  | a list beside `--session` is refused              |
| E4  | a `cc` record below the top is refused with a reason                                              | `--session` without `--set` is refused            |
| E5  | the refusal names this command and no other, and no seat number                                   | with a seat record it names the team (pin)        |
| E6  | with no command to give, the refusal says what is missing                                         | a text with no command and no reason fails        |
| E7  | a record of another team (one the checkout has no seat of) is refused with a reason               | a record of the checkout's own team is accepted   |
| P1  | the seats form behaves as before (pin: the existing tests)                                        |                                                   |
| P2  | a refusal over another name still names it and its retire command (pin)                           |                                                   |

The analyzer is a row of its own: red at fd37ae228, green after, with no change to its
configuration. Every row gets a plant after the change.

E1 and E2 run for ccy and `cc`, each record naming a numbered seat.

The session's name picks the record, and the record alone picks the teams and seats: no team is
given beside it, so it cannot name another team's seats: the form takes no team, and sets what
the seats form sets for the record's own list. A list naming a seat the checkout's pool does not
hold is set as the seats form sets it today; narrowing that is a unit of its own. So R6 changes its
answer: the refusal names the command and it is accepted.

## Before the red rows

The refused text change (fd37ae228) is reverted in its own commit: while the analyzer fails, CI
starts no test.

## Also

A new way to type a command goes on the owner's list, for information. The launch's repair by
team (`--resume <id> --rebind`, ccy only) is the fallback, only if the reviewer finds this design
accepts more than the seats form does.

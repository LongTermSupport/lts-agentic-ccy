## 16:37 · action · — — Phase 1 built; Phase 2 widened to an allowed-token list

Phase 1 built test first: `ccy-sessions retoken NAME TOKEN [--model M] [--dry-run]` with its route, usage text and help-list entry. The token is judged as the restore judges it before anything is closed or written; a running session is closed without compacting with its record kept; the record is rewritten (a flag already there is replaced, a new one goes ahead of any `--`) and restored, then read back. A close that does not end the session leaves the record as it was.

The coordinator widened Phase 2: the fallback may choose only among the tokens a record is allowed (a pinned record is the list of one), and with none having room it stops and reports. Tasks 2.1 to 2.3 and the success criteria now say so. Three record defects found beside this work are filed as issues 234, 235 and 236.

## 00:51 · decision · —

Tests first, then the fix in `internal/sessions/seats.go`. The record reader refuses a row with an empty role or an empty duty, so those states are covered as unreadable records.

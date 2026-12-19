// Package nickname is a seat's short human name, as the team's roster carries it, and the label
// ccy shows for a seat: the nickname next to the seat's id, never instead of it (issue 219).
//
// The limits are the team's: 1 to 24 code points, letters, digits, space, hyphen and underscore,
// and never the shape of a handle. A word that breaks them is no nickname here, so the seat shows
// its id alone, and nothing that reaches a terminal title or a listing holds a control character.
package nickname

import (
	"unicode"
	"unicode/utf8"

	"github.com/LongTermSupport/lts-agentic-teamchat/proto"
)

// MaxLength is the most code points a nickname holds.
const MaxLength = 24

// Lookup is a seat's nickname by its handle, "" for a seat with none.
type Lookup func(handle string) string

// FromMap is a Lookup over a fixed table, the roster's nicknames as read.
func FromMap(byHandle map[string]string) Lookup {
	return func(handle string) string { return byHandle[handle] }
}

// Valid is whether s is a nickname the team accepts.
func Valid(s string) bool {
	n := utf8.RuneCountInString(s)
	if n < 1 || n > MaxLength {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != ' ' && r != '-' && r != '_' {
			return false
		}
	}
	_, isHandle := proto.ParseHandle(s)
	return !isHandle
}

// Label is what ccy shows for the seat id: the id alone for no nickname or one that is not valid,
// else the id with the nickname after it, so a script that reads a listing's first word still
// gets the id.
func Label(id, nick string) string {
	if !Valid(nick) {
		return id
	}
	return id + " (" + nick + ")"
}

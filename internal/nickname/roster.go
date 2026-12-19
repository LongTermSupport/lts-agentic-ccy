package nickname

import (
	"encoding/json"
	"fmt"
	"strings"
)

// rosterMember is the part of a team's status-record member this package reads. The record is
// teamchat's and its own reader is strict, so ccy reads only these two fields and ignores the
// rest, which lets a record from a newer teamchat, or an older one with no nickname, be read.
type rosterMember struct {
	Handle   string `json:"handle"`
	Nickname string `json:"nickname"`
}

// FromRoster reads each member's nickname from a status record's JSON, keyed by handle. A member
// with none, or whose label fails the team's limits, has no entry; a label two members share
// under a case fold is dropped for both, since neither can be told from the other by it. The
// record as a whole is refused only when it is not JSON.
func FromRoster(record []byte) (map[string]string, error) {
	var doc struct {
		Members []rosterMember `json:"members"`
	}
	if err := json.Unmarshal(record, &doc); err != nil {
		return nil, fmt.Errorf("the roster is not readable: %w", err)
	}
	owners := map[string][]string{}
	for _, m := range doc.Members {
		if Valid(m.Nickname) {
			key := strings.ToLower(m.Nickname)
			owners[key] = append(owners[key], m.Handle)
		}
	}
	out := map[string]string{}
	for _, m := range doc.Members {
		if Valid(m.Nickname) && len(owners[strings.ToLower(m.Nickname)]) == 1 {
			out[m.Handle] = m.Nickname
		}
	}
	return out, nil
}

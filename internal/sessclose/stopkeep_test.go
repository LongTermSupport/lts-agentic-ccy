package sessclose

import (
	"errors"
	"strings"
	"testing"
)

// The pane's process removes the record as it goes (its trampoline), which can be after the
// session is already gone from tmux: the record is written back only once that process has
// ended (issue 236).
func TestARecordRemovedByTheExitingPaneAfterTheKillIsStillKept(t *testing.T) {
	w := newWorld(t, "ccy-proj")
	w.find("ccy-proj").ignoreExit = true
	looks := 0
	w.c.Alive = func(pid int) (bool, error) {
		if pid != panePID {
			t.Errorf("asked about pid %d", pid)
		}
		looks++
		if looks < 3 {
			return true, nil
		}
		if looks == 3 {
			if err := w.store.RemoveSession("ccy-proj"); err != nil {
				t.Error(err)
			}
		}
		return false, nil
	}
	r := one(t, w.close(Target{Name: "ccy-proj", NoCompact: true}))
	if r.Outcome != Stopped || !strings.HasSuffix(r.Note, "record kept") || !w.kept("ccy-proj") || looks < 3 {
		t.Fatalf("result %+v, kept %v, looks %d", r, w.kept("ccy-proj"), looks)
	}
}

// A process that will not end, or cannot be looked at, may still remove the record: the close
// says so rather than that the record is kept.
func TestACloseSaysWhenTheRecordMayYetBeRemoved(t *testing.T) {
	for name, c := range map[string]struct {
		alive bool
		err   error
		want  string
	}{
		"still running":  {alive: true, want: "still running"},
		"cannot be read": {err: errors.New("no permission"), want: "no permission"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "ccy-proj")
			w.find("ccy-proj").ignoreExit = true
			w.c.Alive = func(int) (bool, error) { return c.alive, c.err }
			r := one(t, w.close(Target{Name: "ccy-proj", NoCompact: true}))
			if r.Outcome != Failed || !strings.Contains(r.Note, c.want) || !w.kept("ccy-proj") {
				t.Fatalf("result %+v", r)
			}
		})
	}
}

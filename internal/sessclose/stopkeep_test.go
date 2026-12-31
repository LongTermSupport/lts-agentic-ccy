package sessclose

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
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
	_, kept := w.recorded("ccy-proj")
	if r.Outcome != Stopped || !strings.HasSuffix(r.Note, "record kept") || !kept || looks < 3 {
		t.Fatalf("result %+v, kept %v, looks %d", r, kept, looks)
	}
}

// The launcher is the pane process's child and ignores the hang-up while it tidies up, so it can
// remove the record after the pane process has ended.
func TestARecordRemovedByTheLauncherAfterThePaneProcessEndedIsStillKept(t *testing.T) {
	const launcherPID = panePID + 500
	w := newWorld(t, "ccy-proj")
	w.find("ccy-proj").ignoreExit = true
	w.c.Children = func(pid int) ([]int, error) {
		if pid == panePID {
			return []int{launcherPID}, nil
		}
		return nil, nil
	}
	looks := 0
	w.c.Alive = func(pid int) (bool, error) {
		if pid != launcherPID {
			return false, nil
		}
		looks++
		if looks < 3 {
			return true, nil
		}
		return false, w.store.RemoveSession("ccy-proj")
	}
	r := one(t, w.close(Target{Name: "ccy-proj", NoCompact: true}))
	// A launcher the close did not wait for ends after the close has returned.
	for looks < 3 {
		if _, err := w.c.Alive(launcherPID); err != nil {
			t.Fatal(err)
		}
	}
	if _, kept := w.recorded("ccy-proj"); r.Outcome != Stopped || !strings.HasSuffix(r.Note, "record kept") || !kept {
		t.Fatalf("result %+v, kept %v", r, kept)
	}
}

// A launcher may spend the whole exit bound waiting for another program before it ends, so the
// wait after the kill runs longer than that bound.
func TestALauncherThatOutlastsTheExitBoundIsStillWaitedFor(t *testing.T) {
	const launcherPID = panePID + 500
	w := newWorld(t, "ccy-proj")
	w.find("ccy-proj").ignoreExit = true
	w.c.Children = func(int) ([]int, error) { return []int{launcherPID}, nil }
	var first time.Time
	w.c.Alive = func(pid int) (bool, error) {
		if pid != launcherPID {
			return false, nil
		}
		if first.IsZero() {
			first = w.now
		}
		if w.now.Sub(first) < DefaultWaits.Exit+10*time.Second {
			return true, nil
		}
		return false, w.store.RemoveSession("ccy-proj")
	}
	r := one(t, w.close(Target{Name: "ccy-proj", NoCompact: true}))
	if _, kept := w.recorded("ccy-proj"); r.Outcome != Stopped || !strings.HasSuffix(r.Note, "record kept") || !kept {
		t.Fatalf("result %+v, kept %v", r, kept)
	}
}

func TestChildrenOfReadsTheProcessTable(t *testing.T) {
	proc := fstest.MapFS{
		"7/task/7/children": {Data: []byte("8 9 \n")},
		"8/task/8/children": {Data: []byte("x\n")},
		// A directory where the file should be: a read that fails for another reason than absence.
		"10/task/10/children/x": {},
	}
	if got, err := childrenOf(proc, 7); err != nil || !slices.Equal(got, []int{8, 9}) {
		t.Fatalf("children %v, %v", got, err)
	}
	if got, err := childrenOf(proc, 9); err != nil || len(got) != 0 {
		t.Fatalf("a process that has gone: %v, %v", got, err)
	}
	if _, err := childrenOf(proc, 8); err == nil || !strings.Contains(err.Error(), "not a process id") {
		t.Fatalf("a word that is no process id: %v", err)
	}
	if got, err := childrenOf(proc, 10); err == nil || !strings.Contains(err.Error(), "reading ") {
		t.Fatalf("a table that cannot be read: %v, %v", got, err)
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
			if _, kept := w.recorded("ccy-proj"); r.Outcome != Failed || !strings.Contains(r.Note, c.want) || !kept {
				t.Fatalf("result %+v", r)
			}
		})
	}
}

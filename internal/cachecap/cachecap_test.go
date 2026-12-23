package cachecap

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

type rig struct {
	t      *testing.T
	fake   *execx.Fake
	errw   *bytes.Buffer
	home   string
	absent map[string]bool
	capper *Capper
}

// newRig has the npm and pip caches of 600 and 500 bytes under a home, and every tool installed.
func newRig(t *testing.T, limit int64) *rig {
	t.Helper()
	r := &rig{t: t, fake: &execx.Fake{}, errw: &bytes.Buffer{}, home: t.TempDir(), absent: map[string]bool{}}
	r.fill(".npm", 600)
	r.fill(".cache/pip", 500)
	r.capper = &Capper{
		Runner: r.fake,
		LookPath: func(name string) (string, error) {
			if r.absent[name] {
				return "", exec.ErrNotFound
			}
			return "/usr/bin/" + name, nil
		},
		Err:    r.errw,
		Limit:  limit,
		Caches: DefaultCaches(r.home),
	}
	return r
}

// fill makes a cache directory holding one file of n bytes.
func (r *rig) fill(rel string, n int) {
	r.t.Helper()
	dir := filepath.Join(r.home, rel)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "blob"), bytes.Repeat([]byte("x"), n), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

// emptiesOnPrune makes a prune command empty the directory it belongs to, as the real one does.
func (r *rig) emptiesOnPrune(tool, rel string) {
	r.fake.OnFunc([]string{tool}, func(execx.Cmd) (execx.Result, error) {
		return execx.Result{}, os.Remove(filepath.Join(r.home, rel, "blob"))
	})
}

func (r *rig) ran() []string {
	var names []string
	for _, c := range r.fake.Calls() {
		names = append(names, strings.Join(append([]string{c.Name}, c.Args...), " "))
	}
	return names
}

func TestUnderTheLimitNothingIsPruned(t *testing.T) {
	r := newRig(t, 1100)

	if err := r.capper.Once(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(r.ran()) != 0 || r.errw.Len() != 0 {
		t.Fatalf("ran %q, said %q", r.ran(), r.errw)
	}
}

func TestOverTheLimitEachPresentCacheIsPrunedWithItsOwnToolsCommand(t *testing.T) {
	r := newRig(t, 100)
	r.emptiesOnPrune("npm", ".npm")
	r.emptiesOnPrune("pip", ".cache/pip")

	if err := r.capper.Once(context.Background()); err != nil {
		t.Fatal(err)
	}

	want := []string{"npm cache clean --force", "pip cache purge"}
	if got := r.ran(); strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("ran %q, want %q", got, want)
	}
}

func TestOnlyCachesThatExistAreCountedAndPruned(t *testing.T) {
	r := newRig(t, 550)
	if err := os.RemoveAll(filepath.Join(r.home, ".cache")); err != nil {
		t.Fatal(err)
	}
	r.emptiesOnPrune("npm", ".npm")

	if err := r.capper.Once(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := r.ran(); len(got) != 1 || got[0] != "npm cache clean --force" {
		t.Fatalf("ran %q: want only npm, whose 600 bytes pass the limit of 550", got)
	}
}

// A tool that is not installed has nothing to prune and is no failure.
func TestAToolThatIsNotInstalledIsSkippedWithoutAComplaint(t *testing.T) {
	r := newRig(t, 100)
	r.absent["pip"] = true
	r.emptiesOnPrune("npm", ".npm")

	if err := r.capper.Once(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := r.ran(); len(got) != 1 || got[0] != "npm cache clean --force" || r.errw.Len() != 0 {
		t.Fatalf("ran %q, said %q: want only npm pruned, and no complaint of the pip cache left in place", got, r.errw)
	}
}

func TestAFailingPruneIsReportedAndTheNextTickRetries(t *testing.T) {
	r := newRig(t, 100)
	r.emptiesOnPrune("pip", ".cache/pip")
	r.fake.OnError([]string{"npm"}, errors.New("npm is busy"))

	err := r.capper.Once(context.Background())

	if err == nil || !strings.Contains(r.errw.String(), "npm") || !strings.Contains(r.errw.String(), "npm is busy") {
		t.Fatalf("error %v, said %q: want the failure named", err, r.errw)
	}
	r.emptiesOnPrune("npm", ".npm")
	if err := r.capper.Once(context.Background()); err != nil {
		t.Fatalf("the retry failed: %v", err)
	}
}

func TestStillOverTheLimitAfterThePruneIsReported(t *testing.T) {
	r := newRig(t, 100)
	r.fake.On([]string{"npm"}, execx.Result{})
	r.fake.On([]string{"pip"}, execx.Result{})

	err := r.capper.Once(context.Background())

	if err == nil || !strings.Contains(r.errw.String(), "still over") {
		t.Fatalf("error %v, said %q: want the size said to be still over the limit", err, r.errw)
	}
}

func TestTheLimitSettingIsAWholeNumberOfMebibytesAndNeverUnlimited(t *testing.T) {
	for text, want := range map[string]int64{"": 1024 << 20, "1": 1 << 20, "512": 512 << 20} {
		got, err := ParseLimit(text)
		if err != nil || got != want {
			t.Errorf("ParseLimit(%q) = %d, %v; want %d", text, got, err, want)
		}
	}
	for _, text := range []string{"0", "-1", "1.5", "abc", "unlimited", " 5", "9999999999"} {
		_, err := ParseLimit(text)
		if err == nil || !strings.Contains(err.Error(), LimitSetting) {
			t.Errorf("ParseLimit(%q) = %v: want a refusal naming %s", text, err, LimitSetting)
		}
	}
}

func TestWatchChecksAtStartAndOnEveryTickAndStopsWhenCancelled(t *testing.T) {
	r := newRig(t, 100)
	r.emptiesOnPrune("npm", ".npm")
	r.emptiesOnPrune("pip", ".cache/pip")
	ticks := make(chan time.Time)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)

	go func() { done <- r.capper.Watch(ctx, ticks) }()
	ticks <- time.Time{}
	cancel()

	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Watch returned %v, want the cancellation", err)
	}
	if got := len(r.ran()); got != 2 {
		t.Fatalf("ran %d prunes: the start found the caches over the limit and pruned, the tick found them under", got)
	}
}

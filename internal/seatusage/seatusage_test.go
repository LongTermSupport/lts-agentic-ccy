package seatusage_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/seatusage"
)

const (
	work  = "container-a"
	spare = "container-b"
)

// planted stands for a credential: it must reach no file, wherever the report carries it.
const planted = "planted-credential-value"

const report = `{"schema": 1, "generated_at": "2030-01-02T03:04:00Z", "scale": "percent", "error": "` + planted + `", "tokens": [
  {"name": "work", "file": "` + planted + `", "status": "ok", "reason": null, "five_hour_pct": 42.5, "seven_day_pct": 101,
   "resets": {"five_hour": "2030-01-02T05:00:00Z", "seven_day": null}, "claim": "` + planted + `",
   "fetched_at": "2030-01-02T03:00:00Z", "warnings": ["` + planted + `"], "reason_code": null},
  {"name": "spare", "file": "spare.token", "status": "unavailable", "reason": "` + planted + `", "five_hour_pct": null,
   "seven_day_pct": null, "resets": {"five_hour": null, "seven_day": null}, "fetched_at": null, "reason_code": "expired"}
]}`

type fakeCcy struct {
	stdout string
	err    error
	during func()
	calls  int
}

func (f *fakeCcy) report(context.Context) ([]byte, error) {
	f.calls++
	if f.during != nil {
		f.during()
	}

	return []byte(f.stdout), f.err
}

func writer(t *testing.T, runtime string, ccy *fakeCcy) seatusage.Writer {
	t.Helper()
	t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", planted)

	return seatusage.Writer{Runtime: runtime, Report: ccy.report, Now: fixedNow}
}

func fixedNow() time.Time { return time.Date(2030, 1, 2, 3, 5, 6, 700, time.UTC) }

func prepare(t *testing.T, runtime, container, token string) []string {
	t.Helper()

	args, err := seatusage.Prepare(runtime, container, token, "")
	if err != nil {
		t.Fatal(err)
	}

	return args
}

// seen is the file as the seat reads it, through the directory the mount shows.
func seen(t *testing.T, args []string) string {
	t.Helper()

	view, _, found := strings.Cut(args[1], ":")
	if !found {
		t.Fatalf("mount %q", args[1])
	}

	entries, err := os.ReadDir(view)
	if err != nil {
		t.Fatal(err)
	}

	if len(entries) != 1 || entries[0].Name() != "usage.json" {
		t.Fatalf("the seat sees %v", entries)
	}

	text, err := fs.ReadFile(os.DirFS(view), "usage.json")
	if err != nil {
		t.Fatal(err)
	}

	return string(text)
}

const noWindows = `"windows":[{"window":"5h","percent":null,"reset":null},{"window":"7d","percent":null,"reset":null}]`

func unavailable(reason string) string {
	return `{"captured_at":"2030-01-02T03:05:06Z",` + noWindows + `,"status":"unavailable","reason":"` + reason + `"}` + "\n"
}

func TestPrepareMountsOnlyTheViewReadOnlyAndKeepsTheTokenNameOutOfIt(t *testing.T) {
	runtime := t.TempDir()

	args, err := seatusage.Prepare(runtime, work, "work", "z")
	if err != nil {
		t.Fatal(err)
	}

	view := filepath.Join(runtime, "ccy", "usage", work, "view")
	if want := []string{"-v", view + ":/run/ccy/usage:ro,z"}; !slices.Equal(args, want) {
		t.Fatalf("args %q, want %q", args, want)
	}

	entries, err := os.ReadDir(view)
	if err != nil || len(entries) != 0 {
		t.Fatalf("the view holds %v, %v", entries, err)
	}

	if err := seatusage.Remove(runtime, work); err != nil {
		t.Fatal(err)
	}

	if entries, err := os.ReadDir(filepath.Join(runtime, "ccy", "usage")); err != nil || len(entries) != 0 {
		t.Fatalf("after Remove: %v, %v", entries, err)
	}
}

func TestPrepareRefusesANameThatIsNotOneDirectory(t *testing.T) {
	for _, name := range []string{"", ".", "..", "a/b"} {
		if _, err := seatusage.Prepare(t.TempDir(), name, "work", ""); err == nil {
			t.Errorf("container %q was accepted", name)
		}
	}
}

func TestEachSeatGetsItsOwnTokensWindowsAndNothingElse(t *testing.T) {
	runtime := t.TempDir()
	a, b := prepare(t, runtime, work, "work"), prepare(t, runtime, spare, "spare")
	ccy := &fakeCcy{stdout: report}

	if err := writer(t, runtime, ccy).Run(context.Background()); err != nil {
		t.Fatal(err)
	}

	want := `{"captured_at":"2030-01-02T03:00:00Z","windows":[{"window":"5h","percent":42.5,"reset":"2030-01-02T05:00:00Z"},` +
		`{"window":"7d","percent":100,"reset":null}]}` + "\n"
	if got := seen(t, a); got != want {
		t.Errorf("work:\n%s\nwant\n%s", got, want)
	}

	if got := seen(t, b); got != unavailable("expired") {
		t.Errorf("spare:\n%s", got)
	}

	if ccy.calls != 1 {
		t.Fatalf("%d readings, want one for both seats", ccy.calls)
	}
}

// The reader exits non-zero when no token has figures, and its report still says why for each.
func TestAReaderThatExitsNonZeroStillGivesEachSeatItsReason(t *testing.T) {
	runtime := t.TempDir()
	b := prepare(t, runtime, spare, "spare")
	ccy := &fakeCcy{stdout: report, err: errors.New("the usage reader exited 1")}

	if err := writer(t, runtime, ccy).Run(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := seen(t, b); got != unavailable("expired") {
		t.Fatalf("got %s", got)
	}
}

func TestASeatWhoseTokenCannotBeToldSaysWhy(t *testing.T) {
	runtime := t.TempDir()
	unnamed, unlisted := prepare(t, runtime, work, "none"), prepare(t, runtime, spare, "gone")

	if err := writer(t, runtime, &fakeCcy{stdout: report}).Run(context.Background()); err != nil {
		t.Fatal(err)
	}

	if got := seen(t, unnamed); got != unavailable("no-token-name") {
		t.Errorf("no name: %s", got)
	}

	if got := seen(t, unlisted); got != unavailable("token-not-listed") {
		t.Errorf("not listed: %s", got)
	}
}

func TestAReportThatCannotBeReadIsWrittenAsAGapAndFailsTheRun(t *testing.T) {
	for name, ccy := range map[string]*fakeCcy{
		"not JSON":       {stdout: planted, err: errors.New(planted)},
		"another schema": {stdout: `{"schema": 2, "tokens": []}`},
		"no tokens key":  {stdout: `{"schema": 1}`},
	} {
		runtime := t.TempDir()
		a := prepare(t, runtime, work, "work")

		if err := writer(t, runtime, ccy).Run(context.Background()); err == nil {
			t.Errorf("%s: the run passed", name)
		}

		if got := seen(t, a); got != unavailable("report-failed") {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestValuesOutOfTheContractAreNotCarried(t *testing.T) {
	runtime := t.TempDir()
	a := prepare(t, runtime, work, "work")
	odd := `{"schema": 1, "tokens": [{"name": "work", "status": "ok", "five_hour_pct": 12.345, "seven_day_pct": null,
	  "resets": {"five_hour": "` + planted + `", "seven_day": null}, "fetched_at": "` + planted + `"}]}`

	if err := writer(t, runtime, &fakeCcy{stdout: odd}).Run(context.Background()); err == nil {
		t.Error("a report with a time that is no time passed")
	}

	if got := seen(t, a); got != unavailable("report-failed") {
		t.Fatalf("got %s", got)
	}
}

func TestNoSeatMeansNoReading(t *testing.T) {
	ccy := &fakeCcy{stdout: report}

	if err := writer(t, t.TempDir(), ccy).Run(context.Background()); err != nil {
		t.Fatal(err)
	}

	if ccy.calls != 0 {
		t.Fatalf("read %d times with no seat to write", ccy.calls)
	}
}

// A file in the usage root is no seat: it is named, and the seats are still written.
func TestAStrayEntryIsNamedAndStopsNoSeat(t *testing.T) {
	runtime := t.TempDir()
	a := prepare(t, runtime, work, "work")

	if err := os.WriteFile(filepath.Join(runtime, "ccy", "usage", "stray"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	err := writer(t, runtime, &fakeCcy{stdout: report}).Run(context.Background())
	if err == nil || !strings.Contains(err.Error(), "stray") {
		t.Errorf("the run said %v", err)
	}

	if got := seen(t, a); !strings.Contains(got, `"percent":42.5`) {
		t.Fatalf("got %s", got)
	}
}

func TestASeatThatEndedDuringTheReadingIsNoFailure(t *testing.T) {
	runtime := t.TempDir()
	prepare(t, runtime, work, "work")

	ccy := &fakeCcy{stdout: report}
	ccy.during = func() {
		if err := seatusage.Remove(runtime, work); err != nil {
			t.Error(err)
		}
	}

	if err := writer(t, runtime, ccy).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
}

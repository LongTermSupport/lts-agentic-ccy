package tokenfailover

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"
)

// invocation is one run of Main with captured output.
type invocation struct {
	code     int
	out, err string
}

func lookupOf(env map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		value, ok := env[key]

		return value, ok
	}
}

func invoke(t *testing.T, env map[string]string, stdin string, args ...string) invocation {
	t.Helper()

	var out, errOut bytes.Buffer

	deps := Deps{
		Lookup: lookupOf(env),
		Now:    func() time.Time { return time.Unix(now, 0) },
		Stdin:  strings.NewReader(stdin),
		Stdout: &out,
		Stderr: &errOut,
	}

	return invocation{code: Main(context.Background(), deps, args), out: out.String(), err: errOut.String()}
}

// E1: -h and --help print the help and exit 0.
func TestHelp(t *testing.T) {
	for _, flag := range []string{"-h", "--help"} {
		got := invoke(t, nil, "", flag)
		if got.code != 0 {
			t.Fatalf("%s: exit %d", flag, got.code)
		}

		for _, section := range []string{"SYNOPSIS", "DESCRIPTION", "OPTIONS", "EXIT STATUS"} {
			if !strings.Contains(got.out, section) {
				t.Errorf("%s: no %s section in %q", flag, section, got.out)
			}
		}
	}
}

// E2: a percentage 0 to 100, from the option (either form), else the environment, else the default.
func TestPercentages(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		args []string
		max  float64
		move float64
	}{
		{name: "defaults", max: 70, move: 100},
		{name: "options", args: []string{"--max-usage", "55.5", "--move-at=90"}, max: 55.5, move: 90},
		{name: "environment", env: map[string]string{"CCY_TOKEN_FAILOVER_MAX_USAGE": "60", "CCY_TOKEN_FAILOVER_MOVE_AT": "80"}, max: 60, move: 80},
		{name: "option beats environment", env: map[string]string{"CCY_TOKEN_FAILOVER_MAX_USAGE": "60"}, args: []string{"--max-usage=0"}, max: 0, move: 100},
	}

	for _, c := range cases {
		cfg, err := ParseArgs(c.args, lookupOf(c.env))
		if err != nil || cfg.MaxUsage != c.max || cfg.MoveAt != c.move {
			t.Errorf("%s: got %+v %v, want %v and %v", c.name, cfg, err, c.max, c.move)
		}
	}
}

// E2: anything else is exit 64 naming where the value came from.
func TestBadPercentagesAreUsageErrors(t *testing.T) {
	cases := []struct {
		env  map[string]string
		args []string
		from string
	}{
		{args: []string{"--max-usage", "101"}, from: "--max-usage"},
		{args: []string{"--move-at=abc"}, from: "--move-at"},
		{args: []string{"--max-usage"}, from: "--max-usage"},
		{args: []string{"--max-usage=-1"}, from: "--max-usage"},
		{env: map[string]string{"CCY_TOKEN_FAILOVER_MAX_USAGE": ""}, from: "CCY_TOKEN_FAILOVER_MAX_USAGE"},
		{env: map[string]string{"CCY_TOKEN_FAILOVER_MOVE_AT": "x"}, from: "CCY_TOKEN_FAILOVER_MOVE_AT"},
		{args: []string{"--nope"}, from: "--nope"},
	}

	for _, c := range cases {
		got := invoke(t, c.env, "", c.args...)
		if got.code != 64 || !strings.Contains(got.err, c.from) {
			t.Errorf("%v %v: exit %d, stderr %q, want 64 naming %s", c.env, c.args, got.code, got.err, c.from)
		}
	}
}

// E3: --screen-state alone reads a capture on stdin and prints the verdict of internal/screen.
func TestScreenState(t *testing.T) {
	got := invoke(t, nil, "no box here\n", "--screen-state")
	if got.code != 0 || strings.TrimSpace(got.out) != "not-drawn" {
		t.Fatalf("got %+v", got)
	}

	if got := invoke(t, nil, "", "--screen-state", "--dry-run"); got.code != 64 {
		t.Fatalf("with another argument: %+v", got)
	}
}

// E4: --usage-verdicts prints C3 for the report on stdin and takes no lock; an unusable report is exit 4.
func TestUsageVerdictsMode(t *testing.T) {
	doc := `{"schema": 1, "tokens": [{"name": "a", "status": "ok", "five_hour_pct": 10, "seven_day_pct": 20}]}`

	got := invoke(t, nil, doc, "--usage-verdicts")
	if got.code != 0 || !strings.Contains(got.out, "token a ok 0 - 20 usage 20%") {
		t.Fatalf("got %+v", got)
	}

	if got := invoke(t, nil, "nonsense", "--usage-verdicts"); got.code != 4 || !strings.HasPrefix(got.out, "unusable ") {
		t.Fatalf("unusable: %+v", got)
	}

	if got := invoke(t, nil, doc, "--usage-verdicts", "--max-usage", "5"); !strings.Contains(got.out, "token a over") {
		t.Fatalf("the ceiling applies: %+v", got)
	}
}

// E5: whole seconds, at most five digits, leading zeros decimal, anything else exit 5; defaults 60, 300, 480, 300.
func TestDurations(t *testing.T) {
	cfg, err := ParseArgs(nil, lookupOf(nil))
	if err != nil || cfg.StopWait != 60*time.Second || cfg.StartWait != 300*time.Second || cfg.Cooldown != 480*time.Second || cfg.Jitter != 300*time.Second {
		t.Fatalf("defaults: %+v %v", cfg, err)
	}

	cfg, err = ParseArgs(nil, lookupOf(map[string]string{"CCY_TOKEN_FAILOVER_COOLDOWN": "010", "CCY_TOKEN_FAILOVER_JITTER": "00000"}))
	if err != nil || cfg.Cooldown != 10*time.Second || cfg.Jitter != 0 {
		t.Fatalf("leading zeros: %+v %v", cfg, err)
	}

	for _, bad := range []string{"", "x", "-1", "1.5", "123456", " 5"} {
		for _, key := range []string{"STOP_WAIT", "START_WAIT", "COOLDOWN", "JITTER"} {
			got := invoke(t, map[string]string{"CCY_TOKEN_FAILOVER_" + key: bad}, "")
			if got.code != 5 || !strings.Contains(got.err, "CCY_TOKEN_FAILOVER_"+key) {
				t.Errorf("%s=%q: exit %d, stderr %q", key, bad, got.code, got.err)
			}
		}
	}
}

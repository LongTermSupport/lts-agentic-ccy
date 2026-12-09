package tokenfailover

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// E12, E17, E20: the --token of a record's launcher arguments, read and rewritten, never past the
// bare -- that hands the rest to claude.
func TestTokenArguments(t *testing.T) {
	cases := []struct {
		args      []string
		names     []string
		malformed bool
	}{
		{args: []string{"--no-ssh"}},
		{args: []string{"--token", "alpha", "--no-ssh"}, names: []string{"alpha"}},
		{args: []string{"--token=alpha"}, names: []string{"alpha"}},
		{args: []string{"--token", "a", "--token=b"}, names: []string{"a", "b"}},
		{args: []string{"--no-ssh", "--token"}, malformed: true},
		{args: []string{"--token", "--no-ssh"}, malformed: true},
		{args: []string{"--no-ssh", "--", "--token", "claudes"}},
	}

	for _, c := range cases {
		names, malformed := tokenArgs(c.args)
		if !slices.Equal(names, c.names) || malformed != c.malformed {
			t.Errorf("%v: got %v %v, want %v %v", c.args, names, malformed, c.names, c.malformed)
		}
	}

	if got := withToken([]string{"--token", "a", "--no-ssh", "--", "--token", "c"}, "b"); !slices.Equal(got, []string{"--token", "b", "--no-ssh", "--", "--token", "c"}) {
		t.Errorf("rewrite: %v", got)
	}

	if got := withToken([]string{"--token=a"}, "b"); !slices.Equal(got, []string{"--token=b"}) {
		t.Errorf("rewrite of the = form: %v", got)
	}
}

// E14: a token is usable while its earliest token file is dated after today.
func TestEarliestTokenFile(t *testing.T) {
	dir := t.TempDir()

	for _, name := range []string{"alpha.2026-12-20.token", "alpha.2026-12-09.token", "beta.2026-12-01.token", "alphabet.2027-01-01.token", "stray.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if got, found, err := earliestTokenFile(dir, "alpha"); err != nil || !found || got != "2026-12-09" {
		t.Fatalf("alpha: %q %v %v", got, found, err)
	}

	if _, found, err := earliestTokenFile(dir, "gamma"); err != nil || found {
		t.Fatalf("gamma: %v %v", found, err)
	}

	if _, found, err := earliestTokenFile(filepath.Join(dir, "missing"), "alpha"); err != nil || found {
		t.Fatalf("no pool: %v %v", found, err)
	}
}

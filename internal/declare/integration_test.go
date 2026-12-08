package declare

import (
	"context"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

// realClient reads the test host_vars with the Go reader; no query here starts a process.
func realClient(t *testing.T) *Client {
	t.Helper()
	file, err := filepath.Abs(filepath.Join("testdata", "host_vars.yml"))
	if err != nil {
		t.Fatal(err)
	}
	return &Client{File: file}
}

func TestRealDeclared(t *testing.T) {
	teams, err := realClient(t).Declared(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []Team{
		{
			Name: "alpha", Port: 6167, Present: true, ServerName: "alpha.agent-bus.internal", URL: "http://192.0.2.10:6167",
			Description: "Builds the example site",
		},
		{Name: "old", ServerName: "old.agent-bus.internal"},
	}
	if !reflect.DeepEqual(teams, want) {
		t.Fatalf("got %+v", teams)
	}
}

func TestRealLimited(t *testing.T) {
	limits, err := realClient(t).Limited(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []Limit{{Team: "alpha", Prefixes: "CLAUDE/Plan/, docs/", Trusts: "any repository of example-org or example-org/proj"}}
	if !reflect.DeepEqual(limits, want) {
		t.Fatalf("got %+v", limits)
	}
}

func TestRealQueries(t *testing.T) {
	c := realClient(t)
	ctx := context.Background()
	if addr, err := c.Address(ctx); err != nil || addr != "192.0.2.10" {
		t.Fatalf("address %q %v", addr, err)
	}
	teams, err := c.TeamsFor(ctx, "example-org/proj")
	if err != nil || !slices.Equal(teams, []string{"alpha"}) {
		t.Fatalf("teams-for %v %v", teams, err)
	}
	remote, err := c.GithubRemote(ctx, "git@github.com:Example-Org/Proj.git")
	if err != nil || remote != "example-org/proj" {
		t.Fatalf("github-remote %q %v", remote, err)
	}
	remote, err = c.GithubRemote(ctx, "https://example.com/x/y")
	if err != nil || remote != "" {
		t.Fatalf("a non-GitHub remote gave %q %v", remote, err)
	}
	profiles, err := c.ElementTeams(ctx)
	if err != nil || len(profiles) != 0 {
		t.Fatalf("element-teams %+v %v", profiles, err)
	}
}

package seatpolicy_test

import (
	"context"
	"errors"
	"testing"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/launchpolicy"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/teams/seatpolicy"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-teamchat/declare"
	"github.com/LongTermSupport/lts-agentic-teamchat/declare/hostvars"
	"github.com/LongTermSupport/lts-agentic-teamchat/paths"
)

func teamID(t *testing.T, s string) paths.TeamID {
	t.Helper()
	id, err := paths.ParseTeamID(s)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSourceReadsPolicyOfDeclaredTeamsOnly(t *testing.T) {
	t.Parallel()
	r := &fakeRunner{res: execx.Result{Stdout: []byte(policyText)}}
	src := seatpolicy.Source{
		Admin: seatpolicy.Admin{Runner: r, Binary: "/bin/admin"},
		Declaration: func() (declare.Declaration, error) {
			return declare.Declaration{Teams: []declare.Team{{ID: teamID(t, "t1"), State: declare.StatePresent}}}, nil
		},
	}
	got, err := src.Resolve(context.Background(), []seatpolicy.Seat{{Team: "t1", Handle: "work.2"}})
	want := launchpolicy.Policy{Role: "worker", Floor: "sonnet-5.5", FloorEffort: "medium"}
	if err != nil || got != want {
		t.Fatalf("Resolve = %v, %v; want %v", got, err, want)
	}
}

func TestSourceTeamNotDeclaredHereHasNoPolicy(t *testing.T) {
	t.Parallel()
	r := &fakeRunner{err: errors.New("must not run")}
	src := seatpolicy.Source{
		Admin:       seatpolicy.Admin{Runner: r, Binary: "/bin/admin"},
		Declaration: func() (declare.Declaration, error) { return declare.Declaration{}, nil },
	}
	got, err := src.Resolve(context.Background(), []seatpolicy.Seat{{Team: "t9", Handle: "x.1"}})
	if err != nil || got != (launchpolicy.Policy{}) || r.cmd.Name != "" {
		t.Fatalf("Resolve = %v, %v (ran %q)", got, err, r.cmd.Name)
	}
}

func TestSourceModelsComeFromTheDeclaration(t *testing.T) {
	t.Parallel()
	const handle = "myrepo.2+desk.podman"
	d, err := hostvars.Read([]byte(`teamchat_address: 192.0.2.1
teamchat_teams:
  - team: alpha
    state: present
    port: 8448
    description: "The team."
    networks:
      - 192.0.2.0/24
    humans: [alice]
    coordinator: myrepo.1+desk.podman
    trust:
      kind: github
      org: example-org
      repos:
        - repo: example-org/thing
          branches: [main]
    models:
      ` + handle + `: {model: claude-opus-5-5, effort: high}
`))
	if err != nil {
		t.Fatal(err)
	}
	text := "team\talpha\nseat\t" + handle + "\tworker\tenrolled\n"
	r := &fakeRunner{res: execx.Result{Stdout: []byte(text)}}
	src := seatpolicy.Source{
		Admin:       seatpolicy.Admin{Runner: r, Binary: "/bin/admin"},
		Declaration: func() (declare.Declaration, error) { return d, nil },
	}
	got, err := src.Resolve(context.Background(), []seatpolicy.Seat{{Team: "alpha", Handle: handle}})
	want := launchpolicy.Policy{Model: "claude-opus-5-5", Effort: "high"}
	if err != nil || got != want {
		t.Fatalf("Resolve = %v, %v; want %v", got, err, want)
	}
}

func TestSourceRefusesWhenTheAdminFails(t *testing.T) {
	t.Parallel()
	r := &fakeRunner{err: errors.New("exit 1")}
	src := seatpolicy.Source{
		Admin: seatpolicy.Admin{Runner: r, Binary: "/bin/admin"},
		Declaration: func() (declare.Declaration, error) {
			return declare.Declaration{Teams: []declare.Team{{ID: teamID(t, "t1"), State: declare.StatePresent}}}, nil
		},
	}
	if _, err := src.Resolve(context.Background(), []seatpolicy.Seat{{Team: "t1", Handle: "work.2"}}); err == nil {
		t.Fatal("a declared team whose policy cannot be read must refuse the launch")
	}
}

package declare

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

func TestLxcFlagsAreThoseGivenAndNoOther(t *testing.T) {
	m := LxcEntry{
		Team: "alpha", Container: "container-c", User: "agent", Host: "worker", Checkout: "/srv/agent/three",
		Role: "coordinator", Seat: "boxc",
	}
	f := &execx.Fake{}
	script(f, "lxc-add", "CHANGED\tLXC member agent@container-c in team alpha, in /hv.yml\n")
	script(f, "lxc-check", "")
	c := newClient(f)
	ctx := context.Background()
	change, err := c.LxcAdd(ctx, m)
	if err != nil || !change.Changed || !strings.HasPrefix(change.Text, "LXC member agent@container-c") {
		t.Fatalf("%+v %v", change, err)
	}
	want := prefix + " lxc-add --file /hv.yml --team alpha --container container-c --user agent --host worker" +
		" --checkout /srv/agent/three --role coordinator --seat boxc"
	if line := lastLine(t, f); line != want {
		t.Fatalf("ran %q", line)
	}
	if err = c.LxcCheck(ctx, LxcEntry{Role: "worker"}); err != nil {
		t.Fatal(err)
	}
	if line := lastLine(t, f); line != prefix+" lxc-check --file /hv.yml --role worker" {
		t.Fatalf("ran %q", line)
	}
}

func TestLxcAddDryRunReturnsTheEntryLines(t *testing.T) {
	f := &execx.Fake{}
	script(f, "lxc-add", "  - team: alpha\n    container: \"container-c\"\n")
	got, err := newClient(f).LxcAddDryRun(context.Background(), LxcEntry{Team: "alpha"}, false)
	if err != nil || got != "  - team: alpha\n    container: \"container-c\"\n" {
		t.Fatalf("%q %v", got, err)
	}
	if line := lastLine(t, f); line != prefix+" lxc-add --file /hv.yml --team alpha --dry-run" {
		t.Fatalf("ran %q", line)
	}
}

func TestLxcSetRoleNamesTheMemberAndTheRole(t *testing.T) {
	f := &execx.Fake{}
	script(f, "lxc-role", "CHANGED\tLXC member agent@container-a in team alpha is now worker, in /hv.yml\n")
	change, err := newClient(f).LxcSetRole(context.Background(), LxcMember{Team: "alpha", Container: "container-a", User: "agent"}, "worker")
	if err != nil || !change.Changed {
		t.Fatalf("%+v %v", change, err)
	}
	if line := lastLine(t, f); line != prefix+" lxc-role --file /hv.yml --team alpha --container container-a --user agent --role worker" {
		t.Fatalf("ran %q", line)
	}
}

func TestLxcIdentityIsTheRepoAndHostOfACheckoutsHandles(t *testing.T) {
	f := &execx.Fake{}
	script(f, "lxc-identity", "IDENTITY\tproj\tworker\n")
	got, err := newClient(f).LxcIdentity(context.Background(), `{"path":"/srv"}`)
	if err != nil || got != (Identity{Repo: "proj", Host: "worker"}) {
		t.Fatalf("%+v %v", got, err)
	}
	if line := lastLine(t, f); line != prefix+` lxc-identity --file /hv.yml --probe {"path":"/srv"}` {
		t.Fatalf("ran %q", line)
	}
	g := &execx.Fake{}
	script(g, "lxc-identity", "IDENTITY\tproj\n")
	if _, err := newClient(g).LxcIdentity(context.Background(), "{}"); err == nil {
		t.Fatal("a short answer was accepted")
	}
}

func TestLxcScriptIsAskedForByName(t *testing.T) {
	f := &execx.Fake{}
	script(f, "lxc-script", "import os\nprint(1)\n")
	got, err := newClient(f).LxcScript(context.Background(), "root-read")
	if err != nil || got != "import os\nprint(1)\n" {
		t.Fatalf("%q %v", got, err)
	}
	if line := lastLine(t, f); line != prefix+" lxc-script --name root-read" {
		t.Fatalf("ran %q", line)
	}
}

func TestLxcDeriveReadsTheDerivedHandleAndPassesWhatWasRead(t *testing.T) {
	f := &execx.Fake{}
	script(f, "lxc-derive", "DERIVED\tproj\tworker\t2\tproj.2+worker.lxc\n")
	e := LxcEntry{Team: "alpha", Container: "container-a", User: "agent"}
	got, err := newClient(f).LxcDerive(context.Background(), e, `{"path": "/srv/p"}`, "proj.1+worker.lxc=active")
	want := Derived{Repo: "proj", Host: "worker", Seat: "2", Handle: "proj.2+worker.lxc"}
	if err != nil || got != want {
		t.Fatalf("%+v %v", got, err)
	}
	line := prefix + " lxc-derive --file /hv.yml --team alpha --container container-a --user agent" +
		` --probe {"path": "/srv/p"} --roster proj.1+worker.lxc=active`
	if ran := lastLine(t, f); ran != line {
		t.Fatalf("ran %q", ran)
	}
}

func TestLxcDeriveSendsAnEmptyRosterAsAnArgumentAndRefusesAnUnreadableAnswer(t *testing.T) {
	f := &execx.Fake{}
	script(f, "lxc-derive", "DERIVED\tproj\tlocal\t1\tproj.1+local.lxc\n")
	if _, err := newClient(f).LxcDerive(context.Background(), LxcEntry{Team: "alpha"}, "{}", ""); err != nil {
		t.Fatal(err)
	}
	if ran := lastLine(t, f); !strings.HasSuffix(ran, " --probe {} --roster ") {
		t.Fatalf("ran %q", ran)
	}
	g := &execx.Fake{}
	script(g, "lxc-derive", "garbage\n")
	if _, err := newClient(g).LxcDerive(context.Background(), LxcEntry{Team: "alpha"}, "{}", ""); err == nil {
		t.Fatal("an unreadable answer was accepted")
	}
}

func TestLxcCheckoutsReadsThePathAndRepository(t *testing.T) {
	f := &execx.Fake{}
	script(f, "lxc-checkouts", "CHECKOUT\t/srv/agent/one\texample-org/one\tccy\nCHECKOUT\t/srv/agent/two\texample-org/two\t-\n")
	got, err := newClient(f).LxcCheckouts(context.Background(), "[]")
	want := Checkouts{Found: []Checkout{
		{Path: "/srv/agent/one", Repo: "example-org/one", Ccy: true}, {Path: "/srv/agent/two", Repo: "example-org/two"},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
	if ran := lastLine(t, f); ran != prefix+" lxc-checkouts --file /hv.yml --scan []" {
		t.Fatalf("ran %q", ran)
	}
	g := &execx.Fake{}
	script(g, "lxc-checkouts", "CHECKOUT\t/srv/agent/one\texample-org/one\n")
	if _, err = newClient(g).LxcCheckouts(context.Background(), "[]"); err == nil {
		t.Fatal("a short line was accepted")
	}
	h := &execx.Fake{}
	script(h, "lxc-checkouts", "CHECKOUT\t/srv/agent/one\texample-org/one\t-\nSKIPPED\t/var/www\nPARTIAL\n")
	if got, err = newClient(h).LxcCheckouts(context.Background(), "[]"); err != nil || !got.Partial || len(got.Found) != 1 ||
		!slices.Equal(got.Skipped, []string{"/var/www"}) {
		t.Fatalf("a search stopped at a limit: %+v %v", got, err)
	}
}

func TestLxcCompareReadsTheEntryAndItsDifferences(t *testing.T) {
	f := &execx.Fake{}
	script(f, "lxc-compare", "DECLARED\t5\nDIFFERS\trole\t\"worker\"\t\"coordinator\"\nDIFFERS\tseat\t\"2\"\t-\n")
	e := LxcEntry{Team: "alpha", Container: "container-a", User: "agent", Checkout: "/srv/a", Role: "coordinator"}
	got, err := newClient(f).LxcCompare(context.Background(), e)
	want := Declared{Entry: 5, Differs: []Difference{
		{Key: "role", File: `"worker"`, Given: `"coordinator"`}, {Key: "seat", File: `"2"`, Given: "-"},
	}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%+v %v", got, err)
	}
	if ran := lastLine(t, f); ran != prefix+" lxc-compare --file /hv.yml --team alpha --container container-a --user agent"+
		" --checkout /srv/a --role coordinator" {
		t.Fatalf("ran %q", ran)
	}
	for _, bad := range []string{"DECLARED\tx\n", "DECLARED\t1\nDECLARED\t2\n", "DIFFERS\trole\t1\t2\n", "DECLARED\t1\nDIFFERS\trole\n"} {
		g := &execx.Fake{}
		script(g, "lxc-compare", bad)
		if _, err = newClient(g).LxcCompare(context.Background(), e); err == nil {
			t.Fatalf("an unreadable answer was accepted: %q", bad)
		}
	}
}

func TestLxcUpdateAndItsDryRunPassUpdate(t *testing.T) {
	f := &execx.Fake{}
	script(f, "lxc-add", "CHANGED\tLXC member agent@container-a in team alpha updated, in /hv.yml\n")
	c := newClient(f)
	if change, err := c.LxcUpdate(context.Background(), LxcEntry{Team: "alpha"}); err != nil || !change.Changed {
		t.Fatalf("%+v %v", change, err)
	}
	if ran := lastLine(t, f); ran != prefix+" lxc-add --file /hv.yml --team alpha --update" {
		t.Fatalf("ran %q", ran)
	}
	if _, err := c.LxcAddDryRun(context.Background(), LxcEntry{Team: "alpha"}, true); err != nil {
		t.Fatal(err)
	}
	if ran := lastLine(t, f); ran != prefix+" lxc-add --file /hv.yml --team alpha --update --dry-run" {
		t.Fatalf("ran %q", ran)
	}
}

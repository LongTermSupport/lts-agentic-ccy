package jobspec

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/jobs"
)

func record() jobs.Record {
	return jobs.Record{
		ID: "job-0123456789abcdef", Kind: "mail-reader",
		JobFile: "/srv/jobs/job.txt", InputsDir: "/srv/jobs/in",
		ResultDir: "/srv/ccy/jobs/job-0123456789abcdef/result",
		Deadline:  time.Unix(1_000_000, 0), State: jobs.StateStarting,
	}
}

func reader() Profile {
	return Profile{Name: "mail-reader", Tools: []string{"Read", "Grep", "Glob", "Write"}}
}

func built(t *testing.T) Spec {
	t.Helper()
	s, err := Build(reader(), record())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestABuiltSpecPassesItsOwnCheck(t *testing.T) {
	if err := Check(built(t), reader()); err != nil {
		t.Fatal(err)
	}
}

// The container is named from the job id and nothing else, so it can be found and removed by id.
func TestTheContainerIsNamedFromTheJobID(t *testing.T) {
	if got := built(t).Name; got != "ccy-job-0123456789abcdef" {
		t.Fatalf("name %q", got)
	}
}

func TestTheSpecHasTheToolAllowlistAsALaunchFlag(t *testing.T) {
	s := built(t)
	i := slices.Index(s.Argv, "--tools")
	if i < 0 || i+1 >= len(s.Argv) || s.Argv[i+1] != "Read,Grep,Glob,Write" {
		t.Fatalf("argv %q", s.Argv)
	}
}

func TestTheMountsAreInputsReadOnlyAndOneWritableResultDirectory(t *testing.T) {
	var writable []Mount
	for _, m := range built(t).Mounts {
		if !m.ReadOnly {
			writable = append(writable, m)
		}
	}
	if len(writable) != 1 || writable[0].Dest != ResultDest || writable[0].Source != record().ResultDir {
		t.Fatalf("writable mounts %+v", writable)
	}
}

func TestTheSeatHasNoNetworkAndIsRemovedAtExit(t *testing.T) {
	s := built(t)
	if s.Network != "none" || !s.RemoveAtExit {
		t.Fatalf("network %q remove %v", s.Network, s.RemoveAtExit)
	}
}

// The deny file denies every known tool the profile does not name, and none it does, so a tool
// not named is absent twice over: not in the flag, and denied.
func TestTheDenyFileDeniesExactlyTheToolsNotNamed(t *testing.T) {
	s := built(t)
	var doc struct {
		Permissions struct {
			Deny []string `json:"deny"`
		} `json:"permissions"`
	}
	if err := json.Unmarshal([]byte(s.Deny.Content), &doc); err != nil {
		t.Fatal(err)
	}
	for _, name := range reader().Tools {
		if slices.Contains(doc.Permissions.Deny, name) {
			t.Fatalf("%s is allowed by the profile and denied by the file", name)
		}
	}
	for _, name := range KnownTools {
		if !slices.Contains(reader().Tools, name) && !slices.Contains(doc.Permissions.Deny, name) {
			t.Fatalf("%s is not named and not denied", name)
		}
	}
	if s.Deny.Owner != 0 || s.Deny.Mode != 0o444 || !strings.HasPrefix(s.Deny.Path, "/etc/claude-code/") {
		t.Fatalf("deny file %+v", s.Deny)
	}
}

func TestABuildRefusesWhatCannotMakeASafeSpec(t *testing.T) {
	cases := map[string]func(p *Profile, r *jobs.Record){
		"no tools":                        func(p *Profile, _ *jobs.Record) { p.Tools = nil },
		"an unknown tool":                 func(p *Profile, _ *jobs.Record) { p.Tools = []string{"Teleport"} },
		"a comma in a tool":               func(p *Profile, _ *jobs.Record) { p.Tools = []string{"Read,Bash"} },
		"a repeated tool":                 func(p *Profile, _ *jobs.Record) { p.Tools = []string{"Read", "Read"} },
		"a bad job id":                    func(_ *Profile, r *jobs.Record) { r.ID = "job-not-hex/etc" },
		"a relative result dir":           func(_ *Profile, r *jobs.Record) { r.ResultDir = "result" },
		"a relative inputs dir":           func(_ *Profile, r *jobs.Record) { r.InputsDir = "in" },
		"a relative job file":             func(_ *Profile, r *jobs.Record) { r.JobFile = "job.txt" },
		"a colon in a path":               func(_ *Profile, r *jobs.Record) { r.InputsDir = "/srv/in:rw" },
		"a comma in a path":               func(_ *Profile, r *jobs.Record) { r.JobFile = "/srv/job,rw.txt" },
		"a profile with no name":          func(p *Profile, _ *jobs.Record) { p.Name = "" },
		"a result dir that is the inputs": func(_ *Profile, r *jobs.Record) { r.ResultDir = r.InputsDir },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			p, r := reader(), record()
			mutate(&p, &r)
			if _, err := Build(p, r); err == nil {
				t.Fatalf("%s was accepted", name)
			}
		})
	}
}

// Check is the last word before a seat starts: each way a spec could be unsafe, however it came
// to be, is refused with its own words.
func TestACheckRefusesAnUnsafeSpec(t *testing.T) {
	cases := map[string]struct {
		mutate func(s *Spec)
		why    string
	}{
		"no tools flag": {func(s *Spec) { s.Argv = []string{"claude"} }, "--tools"},
		"a different tools value": {func(s *Spec) {
			s.Argv = []string{"claude", "--tools", "Read,Bash"}
		}, "--tools"},
		"a tools flag with no value": {func(s *Spec) { s.Argv = []string{"claude", "--tools"} }, "--tools"},
		"a network":                  {func(s *Spec) { s.Network = "bridge" }, "network"},
		"no removal at exit":         {func(s *Spec) { s.RemoveAtExit = false }, "removed"},
		"a writable input": {func(s *Spec) {
			s.Mounts[1].ReadOnly = false
		}, "writable"},
		"a second writable mount": {func(s *Spec) {
			s.Mounts = append(s.Mounts, Mount{Source: "/srv/x", Dest: "/job/x"})
		}, "writable"},
		"no writable mount": {func(s *Spec) {
			for i := range s.Mounts {
				s.Mounts[i].ReadOnly = true
			}
		}, "writable"},
		"a state directory mounted": {func(s *Spec) {
			s.Mounts = append(s.Mounts, Mount{Source: "/srv/state", Dest: "/root/.claude", ReadOnly: true})
		}, "state"},
		"a state file mounted": {func(s *Spec) {
			s.Mounts = append(s.Mounts, Mount{Source: "/srv/s.json", Dest: "/root/.claude.json", ReadOnly: true})
		}, "state"},
		"a deny file anyone can write":  {func(s *Spec) { s.Deny.Mode = 0o644 }, "deny file"},
		"a deny file not owned by root": {func(s *Spec) { s.Deny.Owner = 1000 }, "deny file"},
		"a deny file outside the managed directory": {func(s *Spec) {
			s.Deny.Path = "/tmp/deny.json"
		}, "deny file"},
		"a deny file that denies nothing": {func(s *Spec) { s.Deny.Content = `{"permissions":{"deny":[]}}` }, "deny"},
		"a deny file that is not json":    {func(s *Spec) { s.Deny.Content = "deny everything" }, "deny"},
		"a deny file that denies an allowed tool": {func(s *Spec) {
			s.Deny.Content = `{"permissions":{"deny":["Read","Bash","Edit","MultiEdit","NotebookEdit","WebFetch","WebSearch","Task"]}}`
		}, "deny"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := built(t)
			c.mutate(&s)
			err := Check(s, reader())
			if err == nil || !strings.Contains(err.Error(), c.why) {
				t.Fatalf("err %v, want a refusal that says %q", err, c.why)
			}
		})
	}
}

package jobspec

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/jobs"
)

const storeDir = "/srv/ccy/jobs"

func record() jobs.Record {
	return jobs.Record{
		ID: "job-0123456789abcdef", Kind: "mail-reader",
		JobFile:   "/srv/ccy/jobs/job-0123456789abcdef/job-file",
		InputsDir: "/srv/ccy/jobs/job-0123456789abcdef/inputs",
		ResultDir: "/srv/ccy/jobs/job-0123456789abcdef/result",
		Deadline:  time.Unix(1_000_000, 0), State: jobs.StateStarting,
	}
}

func reader() Profile {
	return Profile{Name: "mail-reader", Tools: []string{"Read", "Grep", "Glob", "Write"}}
}

func built(t *testing.T) Spec {
	t.Helper()
	s, err := Build(storeDir, reader(), record())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestABuiltSpecPassesItsOwnCheck(t *testing.T) {
	s := built(t)
	c, err := Check(s, storeDir, reader(), record())
	if err != nil {
		t.Fatal(err)
	}
	if c.Spec().Name != s.Name {
		t.Fatalf("checked %+v", c.Spec())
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

// The seat is unprivileged: a non-root user, no capabilities, no new privileges, a read-only root
// and bounded memory and processes.
func TestTheSeatIsUnprivilegedAndBounded(t *testing.T) {
	s := built(t)
	if s.User == "" || strings.HasPrefix(s.User, "0") || !s.DropAllCaps || !s.NoNewPrivs || !s.ReadOnlyRoot || s.Memory == "" || s.Pids <= 0 {
		t.Fatalf("spec %+v", s)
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
	if s.Deny.Owner != 0 || s.Deny.Mode != 0o444 || s.Deny.Path != denyPath {
		t.Fatalf("deny file %+v", s.Deny)
	}
}

func TestABuildRefusesWhatCannotMakeASafeSpec(t *testing.T) {
	cases := map[string]func(p *Profile, r *jobs.Record){
		"no tools":                           func(p *Profile, _ *jobs.Record) { p.Tools = nil },
		"an unknown tool":                    func(p *Profile, _ *jobs.Record) { p.Tools = []string{"Teleport"} },
		"a comma in a tool":                  func(p *Profile, _ *jobs.Record) { p.Tools = []string{"Read,Bash"} },
		"a repeated tool":                    func(p *Profile, _ *jobs.Record) { p.Tools = []string{"Read", "Read"} },
		"a bad job id":                       func(_ *Profile, r *jobs.Record) { r.ID = "job-not-hex/etc" },
		"a job file elsewhere":               func(_ *Profile, r *jobs.Record) { r.JobFile = "/srv/jobs/job.txt" },
		"inputs elsewhere":                   func(_ *Profile, r *jobs.Record) { r.InputsDir = "/root/.claude/projects" },
		"inputs that are a socket directory": func(_ *Profile, r *jobs.Record) { r.InputsDir = "/run/user/1000/podman" },
		"a relative inputs dir":              func(_ *Profile, r *jobs.Record) { r.InputsDir = "in" },
		"a relative job file":                func(_ *Profile, r *jobs.Record) { r.JobFile = "job.txt" },
		"another job's files":                func(_ *Profile, r *jobs.Record) { r.JobFile = storeDir + "/job-00000000000000ff/job-file" },
		"a profile with no name":             func(p *Profile, _ *jobs.Record) { p.Name = "" },
		"a result dir elsewhere":             func(_ *Profile, r *jobs.Record) { r.ResultDir = "/srv/elsewhere/result" },
		"another job's result dir":           func(_ *Profile, r *jobs.Record) { r.ResultDir = storeDir + "/job-00000000000000ff/result" },
		"a relative result dir":              func(_ *Profile, r *jobs.Record) { r.ResultDir = "result" },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			p, r := reader(), record()
			mutate(&p, &r)
			if _, err := Build(storeDir, p, r); err == nil {
				t.Fatalf("%s was accepted", name)
			}
		})
	}
}

// Check is the last word before a seat starts: each way a spec could be unsafe, however it came
// to be, is refused with its own words, and anything else that is not what Build makes is refused
// as a difference.
func TestACheckRefusesAnUnsafeSpec(t *testing.T) {
	cases := map[string]struct {
		mutate func(s *Spec)
		why    string
	}{
		"no tools flag":              {func(s *Spec) { s.Argv = []string{"claude"} }, "--tools"},
		"a different tools value":    {func(s *Spec) { s.Argv = []string{"claude", "--tools", "Read,Bash"} }, "--tools"},
		"a tools flag with no value": {func(s *Spec) { s.Argv = []string{"claude", "--tools"} }, "--tools"},
		"a second tools flag":        {func(s *Spec) { s.Argv = append(s.Argv, "--tools", "Bash") }, "Argv"},
		"an extra flag":              {func(s *Spec) { s.Argv = append(s.Argv, "--dangerously-skip-permissions") }, "Argv"},
		"an allowed-tools flag":      {func(s *Spec) { s.Argv = append(s.Argv, "--allowedTools", "Bash") }, "Argv"},
		"another program":            {func(s *Spec) { s.Argv[0] = "/bin/sh" }, "Argv"},
		"a network":                  {func(s *Spec) { s.Network = "bridge" }, "network"},
		"no removal at exit":         {func(s *Spec) { s.RemoveAtExit = false }, "removed"},
		"a writable input":           {func(s *Spec) { s.Mounts[1].ReadOnly = false }, "writable"},
		"a second writable mount": {func(s *Spec) {
			s.Mounts = append(s.Mounts, Mount{Source: "/srv/x", Dest: "/job/x"})
		}, "writable"},
		"no writable mount": {func(s *Spec) {
			for i := range s.Mounts {
				s.Mounts[i].ReadOnly = true
			}
		}, "writable"},
		"an extra read-only mount": {func(s *Spec) {
			s.Mounts = append(s.Mounts, Mount{Source: "/home/user", Dest: "/home", ReadOnly: true})
		}, "Mounts"},
		"an engine socket mounted read-only": {func(s *Spec) {
			s.Mounts = append(s.Mounts, Mount{Source: "/run/user/1000/podman/podman.sock", Dest: "/run/podman.sock", ReadOnly: true})
		}, "Mounts"},
		"a source under Claude's state at an innocent destination": {func(s *Spec) {
			s.Mounts[1].Source = "/root/.claude/projects"
		}, "Mounts"},
		"the inputs mounted from the host's home": {func(s *Spec) { s.Mounts[1].Source = "/home/user" }, "Mounts"},
		"the result mount from another place":     {func(s *Spec) { s.Mounts[2].Source = "/srv/elsewhere" }, "Mounts"},
		"a state directory mounted": {func(s *Spec) {
			s.Mounts = append(s.Mounts, Mount{Source: "/srv/state", Dest: "/root/.claude", ReadOnly: true})
		}, "state"},
		"a state file mounted": {func(s *Spec) {
			s.Mounts = append(s.Mounts, Mount{Source: "/srv/s.json", Dest: "/root/.claude.json", ReadOnly: true})
		}, "state"},
		"a deny file anyone can write":              {func(s *Spec) { s.Deny.Mode = 0o644 }, "deny file"},
		"a deny file not owned by root":             {func(s *Spec) { s.Deny.Owner = 1000 }, "deny file"},
		"a deny file outside the managed directory": {func(s *Spec) { s.Deny.Path = "/tmp/deny.json" }, "deny file"},
		"a deny file path that climbs":              {func(s *Spec) { s.Deny.Path = "/etc/claude-code/../x.json" }, "Deny"},
		"a deny file that denies nothing":           {func(s *Spec) { s.Deny.Content = `{"permissions":{"deny":[]}}` }, "deny"},
		"a deny file that is not json":              {func(s *Spec) { s.Deny.Content = "deny everything" }, "deny"},
		"a deny file that denies an allowed tool": {func(s *Spec) {
			s.Deny.Content = `{"permissions":{"deny":["Read","Bash","Edit","MultiEdit","NotebookEdit","WebFetch","WebSearch","Task"]}}`
		}, "deny"},
		"a deny file with an allow rule": {func(s *Spec) {
			s.Deny.Content = strings.Replace(s.Deny.Content, `{"permissions":{`, `{"permissions":{"allow":["Bash"],`, 1)
		}, "Deny"},
		"a deny file that sets hooks": {func(s *Spec) {
			s.Deny.Content = strings.Replace(s.Deny.Content, `{"permissions":`, `{"hooks":{},"permissions":`, 1)
		}, "Deny"},
		"a root user":                {func(s *Spec) { s.User = "0:0" }, "User"},
		"capabilities kept":          {func(s *Spec) { s.DropAllCaps = false }, "DropAllCaps"},
		"new privileges allowed":     {func(s *Spec) { s.NoNewPrivs = false }, "NoNewPrivs"},
		"a writable root filesystem": {func(s *Spec) { s.ReadOnlyRoot = false }, "ReadOnlyRoot"},
		"no memory limit":            {func(s *Spec) { s.Memory = "" }, "Memory"},
		"no process limit":           {func(s *Spec) { s.Pids = 0 }, "Pids"},
		"another container name":     {func(s *Spec) { s.Name = "ccy-job-ffffffffffffffff" }, "Name"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			s := built(t)
			c.mutate(&s)
			_, err := Check(s, storeDir, reader(), record())
			if err == nil || !strings.Contains(err.Error(), c.why) {
				t.Fatalf("err %v, want a refusal that says %q", err, c.why)
			}
		})
	}
}

// A spec built for one record is not accepted for another job: Check rebuilds from the record.
// A store that is not a path a mount can name is refused, whatever the record says.
func TestAStoreThatCannotBeMountedIsRefused(t *testing.T) {
	for _, dir := range []string{"jobs", "/srv/a:b", "/srv/a,b"} {
		r := record()
		r.JobFile, r.InputsDir, r.ResultDir = jobs.Paths(dir, r.ID)
		if _, err := Build(dir, reader(), r); err == nil {
			t.Fatalf("store %q was accepted", dir)
		}
	}
}

func TestASpecForAnotherJobIsRefused(t *testing.T) {
	s := built(t)
	other := record()
	other.ID = "job-00000000000000ff"
	other.JobFile, other.InputsDir, other.ResultDir = jobs.Paths(storeDir, other.ID)
	if _, err := Check(s, storeDir, reader(), other); err == nil {
		t.Fatal("a spec for one job passed for another")
	}
}

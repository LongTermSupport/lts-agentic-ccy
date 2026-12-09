// Package launchpolicy is the seat policy of one launch (issue 158): the role and model floor
// teamchat's `run` holds the session to, and the model and effort the team declares for its
// seat. The host works it out from `teamchat-admin team policy` and the team's declaration, and
// hands it to the container in launch-policy.json beside desired.json in the membership
// directory; desired.json is teamchat's own format and carries none of it.
package launchpolicy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

// File is the policy's name in the membership directory.
const File = "launch-policy.json"

// ErrPolicy is a launch-policy.json that cannot be trusted.
var ErrPolicy = errors.New("the launch policy is not usable")

// Roles are the roles teamchat run's --role takes for a launch of ccy or host cc.
var Roles = []string{"coordinator", "worker", "deployer"}

// Policy is one launch's policy; the zero value is a team that sets none. Role, Floor and
// FloorEffort go together or not at all, as teamchat run takes them.
type Policy struct {
	Role        string `json:"role,omitempty"`
	Floor       string `json:"floor,omitempty"`
	FloorEffort string `json:"floor_effort,omitempty"`
	Model       string `json:"model,omitempty"`
	Effort      string `json:"effort,omitempty"`
}

// RunFlags are the flags teamchat run is given for the floor, none when there is no floor.
func (p Policy) RunFlags() []string {
	if p.Floor == "" {
		return nil
	}
	return []string{"--role", p.Role, "--floor", p.Floor, "--floor-effort", p.FloorEffort}
}

// ClaudeFlags is args (claude and its arguments) with the declared model and effort added after
// claude, each one the arguments do not already name: what the person typed wins.
func (p Policy) ClaudeFlags(args []string) []string {
	if len(args) == 0 {
		return args
	}
	var add []string
	if p.Model != "" && !names(args, "--model") {
		add = append(add, "--model", p.Model)
	}
	if p.Effort != "" && !names(args, "--effort") {
		add = append(add, "--effort", p.Effort)
	}
	return slices.Concat(args[:1], add, args[1:])
}

func names(args []string, flag string) bool {
	return slices.ContainsFunc(args, func(a string) bool { return a == flag || strings.HasPrefix(a, flag+"=") })
}

// Check holds p to what teamchat run takes: the floor flags all or none, a known role, and each
// value one word that is not an option.
func (p Policy) Check() error {
	if (p.Role == "") != (p.Floor == "") || (p.Floor == "") != (p.FloorEffort == "") {
		return fmt.Errorf("%w: role, floor and floor_effort go together or not at all", ErrPolicy)
	}
	if p.Role != "" && !slices.Contains(Roles, p.Role) {
		return fmt.Errorf("%w: role %q is not one of %s", ErrPolicy, p.Role, strings.Join(Roles, ", "))
	}
	for name, v := range map[string]string{"role": p.Role, "floor": p.Floor, "floor_effort": p.FloorEffort, "model": p.Model, "effort": p.Effort} {
		if strings.HasPrefix(v, "-") || strings.ContainsFunc(v, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
			return fmt.Errorf("%w: %s %q is not one word", ErrPolicy, name, v)
		}
	}
	return nil
}

// Write stores p in dir, 0600 and atomically. A zero policy removes any file an earlier launch
// of the session left, so no stale policy outlives a team that dropped its own.
func Write(dir string, p Policy) error {
	if err := p.Check(); err != nil {
		return err
	}
	path := filepath.Join(dir, File)
	if p == (Policy{}) {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove the stale launch policy %s: %w", path, err)
		}
		return nil
	}
	data, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("encode the launch policy: %w", err)
	}
	if err = fsx.WriteAtomic(path, "launch policy", data, 0o600); err != nil {
		return fmt.Errorf("write the launch policy: %w", err)
	}
	return nil
}

// Read is the policy in dir; no file is the zero policy.
func Read(dir string) (Policy, error) {
	path := filepath.Join(dir, File)
	data, err := rootfs.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Policy{}, nil
	}
	if err != nil {
		return Policy{}, fmt.Errorf("read the launch policy %s: %w", path, err)
	}
	var p Policy
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err = dec.Decode(&p); err != nil {
		return Policy{}, fmt.Errorf("%w: %s: %w", ErrPolicy, path, err)
	}
	if dec.More() {
		return Policy{}, fmt.Errorf("%w: %s: more than one JSON value", ErrPolicy, path)
	}
	if err = p.Check(); err != nil {
		return Policy{}, fmt.Errorf("%s: %w", path, err)
	}
	return p, nil
}

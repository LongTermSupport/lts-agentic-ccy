// Package releasemanifest is ccy-manifest.json: what a release holds and how each command is
// installed, so an installer reads the lists instead of typing them (issue 282).
package releasemanifest

import (
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Manifest is the file's content. A reader refuses a Schema it does not know, so a change to what
// a key means takes a number never used before.
type Manifest struct {
	Schema    int       `json:"schema"`
	Version   string    `json:"version"`
	Commit    string    `json:"commit"`
	Teamchat  string    `json:"teamchat"`
	Container string    `json:"container"`
	Go        string    `json:"go"`
	Libs      []string  `json:"libs"`
	Commands  []Command `json:"commands"`
	Files     []File    `json:"files"`
	Owned     []Dir     `json:"owned"`
}

// Command is one released command: its asset's base name and how it is installed. The directory
// behind a class is the installer's choice. An optional command is one a host may go without.
type Command struct {
	Asset    string `json:"asset"`
	Name     string `json:"name"`
	Class    Class  `json:"class"`
	Optional bool   `json:"optional"`
}

// Class is where a command is installed.
type Class string

// The classes.
const (
	UserBin     Class = "user-bin"     // on the user's PATH
	LauncherLib Class = "launcher-lib" // beside the launcher
	CCLib       Class = "cc-lib"       // beside cc
	Image       Class = "image"        // built into the container image from source, not taken from the asset
	Gate        Class = "gate"         // fetched by a QA gate and run by path
	None        Class = "none"         // installed by nothing here
)

const (
	launcherDir = "files/var/local/claude-yolo"
	launcher    = launcherDir + "/claude-yolo"
	dockerfile  = launcherDir + "/Dockerfile"
)

var (
	// calledByUnderscore is a command only programs call, under its installed name.
	calledByUnderscore = regexp.MustCompile(`\b_ccy-[a-z]+(-[a-z]+)*`)

	containerLine   = regexp.MustCompile(`(?m)^REQUIRED_CONTAINER_VERSION="([^"]+)"`)
	teamchatLine    = regexp.MustCompile(`(?m)^\s*(?:require\s+)?github\.com/LongTermSupport/lts-agentic-teamchat (v\S+)`)
	labelLine       = regexp.MustCompile(`(?m)^LABEL claude-yolo-version="([^"]+)"`)
	argTeamchatLine = regexp.MustCompile(`(?m)^ARG TEAMCHAT_VERSION="([^"]+)"`)
	argGoLine       = regexp.MustCompile(`(?m)^ARG GO_VERSION="([^"]+)"`)
)

// installs is how each released command is installed; the asset is filled in by Build, and a
// command with no row stops it.
var installs = map[string]Command{
	"agent-bus-lightning":        {Name: "agent-bus-lightning", Class: None},
	"cc-claude":                  {Name: "cc-claude", Class: CCLib},
	"cc-project-dir":             {Name: "cc-project-dir", Class: CCLib},
	"cc-token":                   {Name: "cc-token", Class: CCLib},
	"ccc":                        {Name: "ccc", Class: UserBin, Optional: true},
	"ccy-cache-cap":              {Name: "_ccy-cache-cap", Class: Image},
	"ccy-defect-report":          {Name: "ccy-defect-report", Class: Image},
	"ccy-network-policy":         {Name: "_ccy-network-policy", Class: UserBin},
	"ccy-pin-host-keys":          {Name: "_ccy-pin-host-keys", Class: Image},
	"ccy-session-screen-watch":   {Name: "_ccy-session-screen-watch", Class: UserBin},
	"ccy-session-token-failover": {Name: "_ccy-session-token-failover", Class: UserBin},
	"ccy-session-token-name":     {Name: "ccy-session-token-name", Class: Image},
	"ccy-session-usage-snapshot": {Name: "_ccy-session-usage-snapshot", Class: UserBin},
	"ccy-sessions":               {Name: "ccy-sessions", Class: UserBin},
	"ccy-ssh-alias":              {Name: "_ccy-ssh-alias", Class: UserBin},
	"ccy-start-claude":           {Name: "_ccy-start-claude", Class: Image},
	"ccy-teams":                  {Name: "ccy-teams", Class: UserBin},
	"ccy-token-usable":           {Name: "_ccy-token-usable", Class: UserBin},
	"ccy-verify-release":         {Name: "ccy-verify-release", Class: UserBin, Optional: true},
	"claude-yolo":                {Name: "claude-yolo", Class: LauncherLib},
	"container-images":           {Name: "container-images", Class: UserBin},
	"lxcfreeze":                  {Name: "lxcfreeze", Class: UserBin, Optional: true},
	"pingbus-status-line":        {Name: "pingbus-status-line", Class: None},
	"podfreeze":                  {Name: "podfreeze", Class: UserBin, Optional: true},
	"qa-bash-limits":             {Name: "qa-bash-limits", Class: None},
	"qa-builder-context":         {Name: "qa-builder-context", Class: None},
	"qa-command-class":           {Name: "qa-command-class", Class: None},
	"qa-doc-links":               {Name: "qa-doc-links", Class: None},
	"qa-image-version-bump":      {Name: "qa-image-version-bump", Class: None},
	"qa-lxc-attach-streams":      {Name: "qa-lxc-attach-streams", Class: Gate},
	"qa-nokill-containerwatch":   {Name: "qa-nokill-containerwatch", Class: Gate},
	"qa-test-tools":              {Name: "qa-test-tools", Class: None},
	"teamchat-lightning":         {Name: "teamchat-lightning", Class: None},
}

// Build reads the manifest of the release tag at commit from the checkout at root.
func Build(root, tag, commit string) (Manifest, error) {
	m := Manifest{Schema: 1, Version: strings.TrimPrefix(tag, "v"), Commit: commit, Owned: ownedDirs()}
	checkout := os.DirFS(root)
	if err := m.readVersions(checkout); err != nil {
		return Manifest{}, err
	}
	libs, err := fs.ReadDir(checkout, path.Join(launcherDir, "lib"))
	if err != nil {
		return Manifest{}, err
	}
	for _, e := range libs {
		if !e.IsDir() {
			m.Libs = append(m.Libs, path.Join(launcherDir, "lib", e.Name()))
		}
	}
	if m.Commands, err = commands(checkout); err != nil {
		return Manifest{}, err
	}
	if m.Files, err = packedFiles(checkout); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// readVersions fills the versions, each of which an installer checks the image against, so one
// stated in two places must agree.
func (m *Manifest) readVersions(checkout fs.FS) error {
	var label, argTeamchat string
	for _, f := range []struct {
		file string
		line *regexp.Regexp
		into *string
	}{
		{launcher, containerLine, &m.Container},
		{dockerfile, labelLine, &label},
		{"go.mod", teamchatLine, &m.Teamchat},
		{dockerfile, argTeamchatLine, &argTeamchat},
		{dockerfile, argGoLine, &m.Go},
	} {
		text, err := fs.ReadFile(checkout, f.file)
		if err != nil {
			return err
		}
		found := f.line.FindStringSubmatch(string(text))
		if found == nil {
			return fmt.Errorf("%s has no line matching %s", f.file, f.line)
		}
		*f.into = found[1]
	}
	if label != m.Container {
		return fmt.Errorf("the launcher requires container %s, but claude-yolo-version in %s is %s", m.Container, dockerfile, label)
	}
	if argTeamchat != m.Teamchat {
		return fmt.Errorf("go.mod requires teamchat %s, but TEAMCHAT_VERSION in %s is %s", m.Teamchat, dockerfile, argTeamchat)
	}
	return nil
}

// commands is one row for each asset: the release builds one for each of these directories
// (release.yml).
func commands(checkout fs.FS) ([]Command, error) {
	var all []Command
	for _, parent := range []string{"cmd", "qa/cmd"} {
		entries, err := fs.ReadDir(checkout, parent)
		if err != nil {
			return nil, err
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			c, known := installs[e.Name()]
			if !known {
				return nil, fmt.Errorf("%s/%s has no row in the release manifest's table of installs", parent, e.Name())
			}
			c.Asset = e.Name()
			all = append(all, c)
		}
	}
	slices.SortFunc(all, func(a, b Command) int { return strings.Compare(a.Asset, b.Asset) })
	return all, nil
}

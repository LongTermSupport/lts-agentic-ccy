// Package releaseverify compares an install, or a kept copy, with a signed release. It needs no
// network: the caller holds the release's files and the signers it trusts.
package releaseverify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/releasemanifest"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

// Request is a release's files, as the caller holds them, and the directories to compare.
type Request struct {
	// Sums is the release's sha256sums.txt, Signature its signature, Signers an ssh-keygen
	// allowed signers file of the caller's own, and Manifest the release's ccy-manifest.json.
	Sums, Signature, Signers, Manifest string
	// Arch is the architecture the commands were taken for, amd64 or arm64.
	Arch string
	Dirs map[releasemanifest.Class]string
}

// Report is what was compared: the release's version, how many entries, and each difference.
type Report struct {
	Version     string
	Checked     int
	Differences []string
}

const (
	// manifestAsset is the manifest's name in the checksums.
	manifestAsset = "ccy-manifest.json"
	// principal and namespace are what the release signs its checksums as (release.yml).
	principal = "release"
	namespace = "file"
	// schema is the manifest format this reads.
	schema = 1
)

// installedClasses are the classes a host install holds, each needing its directory; a gate
// command is compared only when a directory is given.
var installedClasses = []releasemanifest.Class{
	releasemanifest.UserBin, releasemanifest.LauncherLib, releasemanifest.CCLib, releasemanifest.ImageContext,
}

// entry is one file the release says is installed.
type entry struct {
	class    releasemanifest.Class
	name     string
	digest   string
	optional bool
}

// Verify compares the directories with the release. An error is a release or a request that
// cannot be trusted or answered; what differs in the directories is in the report.
func Verify(ctx context.Context, run execx.Runner, r Request) (Report, error) {
	if r.Arch != "amd64" && r.Arch != "arm64" {
		return Report{}, fmt.Errorf("unknown architecture %q: want amd64 or arm64", r.Arch)
	}

	sums, err := signedSums(ctx, run, r)
	if err != nil {
		return Report{}, err
	}

	m, err := signedManifest(r.Manifest, sums)
	if err != nil {
		return Report{}, err
	}

	entries, err := wanted(m, sums, r)
	if err != nil {
		return Report{}, err
	}

	report := Report{Version: m.Version}
	if err := report.compare(entries, r.Dirs); err != nil {
		return Report{}, err
	}

	if err := report.extras(m.Owned, entries, r.Dirs); err != nil {
		return Report{}, err
	}

	return report, nil
}

// signedSums is the checksums by name, once their signature verifies. The bytes verified are the
// bytes parsed.
func signedSums(ctx context.Context, run execx.Runner, r Request) (map[string]string, error) {
	data, err := rootfs.ReadFileFollowing(r.Sums)
	if err != nil {
		return nil, err
	}

	if _, err := run.Run(ctx, execx.Cmd{
		Name:  "ssh-keygen",
		Args:  []string{"-Y", "verify", "-f", r.Signers, "-I", principal, "-n", namespace, "-s", r.Signature},
		Stdin: bytes.NewReader(data),
	}); err != nil {
		return nil, fmt.Errorf("the signature of %s does not verify against %s: %w", r.Sums, r.Signers, err)
	}

	sums := map[string]string{}

	for line := range strings.Lines(string(data)) {
		digest, name, found := strings.Cut(strings.TrimSuffix(line, "\n"), "  ")
		if !found || len(digest) != hex.EncodedLen(sha256.Size) {
			return nil, fmt.Errorf("%s has a line that is not a checksum: %q", r.Sums, line)
		}

		sums[name] = digest
	}

	return sums, nil
}

func signedManifest(path string, sums map[string]string) (releasemanifest.Manifest, error) {
	var m releasemanifest.Manifest

	data, err := rootfs.ReadFileFollowing(path)
	if err != nil {
		return m, err
	}

	if digest(data) != sums[manifestAsset] {
		return m, fmt.Errorf("%s is not the %s the signed checksums list", path, manifestAsset)
	}

	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("%s: %w", path, err)
	}

	if m.Schema != schema {
		return m, fmt.Errorf("%s has schema %d, and this reads schema %d", path, m.Schema, schema)
	}

	if len(m.Files) == 0 {
		return m, fmt.Errorf("%s lists no files: the release is too old to be compared", path)
	}

	return m, nil
}

// wanted is every entry the directories are compared with.
func wanted(m releasemanifest.Manifest, sums map[string]string, r Request) ([]entry, error) {
	for class := range r.Dirs {
		if class != releasemanifest.Gate && !slices.Contains(installedClasses, class) {
			return nil, fmt.Errorf("class %q is never compared: no directory is taken for it", class)
		}
	}

	var all []entry

	add := func(e entry) error {
		if _, given := r.Dirs[e.class]; !given {
			if slices.Contains(installedClasses, e.class) {
				return fmt.Errorf("the release installs files of class %s: give its directory", e.class)
			}

			return nil
		}

		if !filepath.IsLocal(e.name) {
			return fmt.Errorf("the manifest's name %q leaves its directory", e.name)
		}

		all = append(all, e)

		return nil
	}

	for _, c := range m.Commands {
		asset := c.Asset + "-linux-" + r.Arch
		if _, given := r.Dirs[c.Class]; given && sums[asset] == "" {
			return nil, fmt.Errorf("the signed checksums do not list %s", asset)
		}

		if err := add(entry{class: c.Class, name: c.Name, digest: sums[asset], optional: c.Optional}); err != nil {
			return nil, err
		}
	}

	for _, f := range m.Files {
		if err := add(entry{class: f.Class, name: f.Name, digest: f.SHA256}); err != nil {
			return nil, err
		}
	}

	return all, nil
}

func (report *Report) compare(entries []entry, dirs map[releasemanifest.Class]string) error {
	for _, e := range entries {
		path := filepath.Join(dirs[e.class], e.name)

		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			if !e.optional {
				report.differ("%s is missing", path)
			}

			continue
		}

		if err != nil {
			return err
		}

		report.Checked++

		if !info.Mode().IsRegular() {
			report.differ("%s is not a regular file", path)

			continue
		}

		data, err := rootfs.ReadFileFollowing(path)
		if err != nil {
			return err
		}

		if digest(data) != e.digest {
			report.differ("%s differs from the release", path)
		}
	}

	return nil
}

// extras reports what an owned directory holds that the release does not.
func (report *Report) extras(owned []releasemanifest.Dir, entries []entry, dirs map[releasemanifest.Class]string) error {
	for _, dir := range owned {
		base, given := dirs[dir.Class]
		if !given {
			continue
		}

		if !filepath.IsLocal(dir.Name) {
			return fmt.Errorf("the manifest's name %q leaves its directory", dir.Name)
		}

		held := map[string]bool{}

		for _, e := range entries {
			if e.class == dir.Class {
				held[filepath.Clean(e.name)] = true
			}
		}

		if err := report.unheld(base, dir.Name, held); err != nil {
			return err
		}
	}

	return nil
}

// unheld reports each file under base's directory dir whose name under base is not held.
func (report *Report) unheld(base, dir string, held map[string]bool) error {
	root := filepath.Join(base, dir)

	resolved, err := filepath.EvalSymlinks(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return err
	}

	return filepath.WalkDir(resolved, func(path string, found fs.DirEntry, err error) error {
		if err != nil || found.IsDir() {
			return err
		}

		rel, err := filepath.Rel(resolved, path)
		if err != nil {
			return err
		}

		if !held[filepath.Join(dir, rel)] {
			report.differ("%s is not part of the release", filepath.Join(root, rel))
		}

		return nil
	})
}

func (report *Report) differ(format, path string) {
	report.Differences = append(report.Differences, fmt.Sprintf(format, path))
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}

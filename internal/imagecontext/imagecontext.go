// Package imagecontext reads what an image build takes from its build context: the one answer the
// version bump gate and the launch's hash share.
package imagecontext

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
)

const (
	// dockerfileName is the Dockerfile's name in its context.
	dockerfileName = "Dockerfile"
	// hashLen is how many hex digits the launch's image label keeps.
	hashLen = 16
)

var (
	escapeDirective = regexp.MustCompile(`(?im)^#\s*escape\s*=`)
	versionLabel    = regexp.MustCompile(`(?m)^LABEL claude-yolo-version="([^"]+)"`)
)

// Image is what an image's labels say it was built from: the context hash and the container
// version. An empty field is a label the image does not have.
type Image struct{ Hash, Version string }

// Installed is the Image a build of the context in dir would carry.
func Installed(dir string) (Image, error) {
	text, err := rootfs.ReadFileFollowing(filepath.Join(dir, dockerfileName))
	if err != nil {
		return Image{}, err
	}

	label := versionLabel.FindSubmatch(text)
	if label == nil {
		return Image{}, fmt.Errorf("%s in %s has no claude-yolo-version label", dockerfileName, dir)
	}

	hash, err := Hash(dir)
	if err != nil {
		return Image{}, err
	}

	return Image{Hash: hash, Version: string(label[1])}, nil
}

// Sources are the build context paths the Dockerfile text copies, as it writes them. A form this
// cannot read is an error, never a source left out.
func Sources(dockerfile string) ([]string, error) {
	if escapeDirective.MatchString(dockerfile) {
		return nil, errors.New("an escape directive is not read")
	}

	var all []string

	for _, line := range instructions(dockerfile) {
		sources, err := contextSources(line)
		if err != nil {
			return nil, fmt.Errorf("%q: %w", line, err)
		}

		all = append(all, sources...)
	}

	return all, nil
}

// Hash is the digest of the Dockerfile in dir and of every file it copies from dir, each under its
// name and length.
func Hash(dir string) (string, error) {
	text, err := rootfs.ReadFileFollowing(filepath.Join(dir, dockerfileName))
	if err != nil {
		return "", err
	}

	sources, err := Sources(string(text))
	if err != nil {
		return "", fmt.Errorf("%s in %s: %w", dockerfileName, dir, err)
	}

	names := []string{dockerfileName}
	// The build follows a link it is told to copy, and copies one it finds below a directory as a link.
	followed := map[string]bool{dockerfileName: true}

	for _, source := range sources {
		if err := inContext(dir, path.Clean(source)); err != nil {
			return "", fmt.Errorf("%s copies %s: %w", dockerfileName, source, err)
		}

		found, err := filesOf(dir, path.Clean(source))
		if err != nil {
			return "", fmt.Errorf("%s copies %s: %w", dockerfileName, source, err)
		}

		names = append(names, found...)
		followed[path.Clean(source)] = true
	}

	slices.Sort(names)

	sum := sha256.New()

	for _, name := range slices.Compact(names) {
		if err := addFile(sum, dir, name, followed[name]); err != nil {
			return "", err
		}
	}

	return hex.EncodeToString(sum.Sum(nil))[:hashLen], nil
}

// inContext refuses a source reached by a link that is absolute or leads out of dir: the builder
// resolves it inside the context, so the host would read another file than the build does.
func inContext(dir, source string) (err error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, root.Close()) }()

	_, err = root.Stat(source)

	return err
}

// filesOf are the names under dir of source: itself, or every entry below it.
func filesOf(dir, source string) ([]string, error) {
	var names []string

	err := fs.WalkDir(os.DirFS(dir), source, func(name string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			names = append(names, name)
		}

		return err
	})

	return names, err
}

// addFile writes one name to the hash: a link as the name of its target, and what the build
// reads through a followed name as that file's content.
func addFile(to io.Writer, dir, name string, followed bool) error {
	full := filepath.Join(dir, filepath.FromSlash(name))

	info, err := os.Lstat(full)
	if err != nil {
		return err
	}

	link := info.Mode()&fs.ModeSymlink != 0
	if link && name != dockerfileName {
		target, err := os.Readlink(full)
		if err != nil {
			return err
		}

		if err := addEntry(to, "link", name, []byte(target)); err != nil {
			return err
		}
	}

	if link && !followed {
		return nil
	}

	data, err := rootfs.ReadFileFollowing(full)
	if err != nil {
		return err
	}

	return addEntry(to, "file", name, data)
}

// addEntry frames one record of the hash by its kind, name and length.
func addEntry(to io.Writer, kind, name string, data []byte) error {
	if _, err := fmt.Fprintf(to, "%s\x00%s\x00%d\x00", kind, name, len(data)); err != nil {
		return err
	}

	_, err := to.Write(data)

	return err
}

// instructions are a Dockerfile's instructions, each on one line: continuations are joined, and
// comment and blank lines are dropped, as the builder drops them.
func instructions(text string) []string {
	var (
		lines   []string
		pending string
	)

	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		if head, continued := strings.CutSuffix(line, `\`); continued {
			pending += head

			continue
		}

		lines = append(lines, pending+line)
		pending = ""
	}

	return append(lines, pending)
}

// contextSources are the build-context paths one instruction reads.
func contextSources(line string) ([]string, error) {
	words := strings.Fields(line)
	if len(words) == 0 {
		return nil, nil
	}

	switch strings.ToUpper(words[0]) {
	case "ADD":
		return nil, errors.New("COPY is read, not ADD")
	case "RUN":
		return nil, contextMount(words[1:])
	case "COPY":
		return copySources(words[1:])
	default:
		return nil, nil
	}
}

// contextMount refuses a RUN flag that mounts the build context, which is not read.
func contextMount(args []string) error {
	for _, arg := range args {
		if !strings.HasPrefix(arg, "--") {
			return nil
		}

		options, isMount := strings.CutPrefix(arg, "--mount=")
		if !isMount {
			continue
		}

		fields := strings.Split(options, ",")
		elsewhere := slices.ContainsFunc(fields, func(field string) bool {
			switch field {
			case "type=cache", "type=secret", "type=ssh", "type=tmpfs":
				return true
			default:
				return strings.HasPrefix(field, "from=")
			}
		})

		if !elsewhere {
			return fmt.Errorf("what %s takes from the context is not read", arg)
		}
	}

	return nil
}

func copySources(args []string) ([]string, error) {
	for len(args) > 0 && strings.HasPrefix(args[0], "--") {
		switch flag, _, _ := strings.Cut(args[0], "="); flag {
		case "--from":
			return nil, nil
		case "--chown", "--chmod":
			args = args[1:]
		default:
			return nil, fmt.Errorf("the flag %s is not known", flag)
		}
	}

	if len(args) < 2 {
		return nil, errors.New("no source and destination")
	}

	sources := args[:len(args)-1]

	for _, source := range sources {
		if strings.HasPrefix(source, "[") || strings.HasPrefix(source, "<<") || strings.ContainsAny(source, "$*?") {
			return nil, fmt.Errorf("which file %s names cannot be told", source)
		}

		if clean := path.Clean(source); clean == ".." || strings.HasPrefix(clean, "../") {
			return nil, fmt.Errorf("%s is outside the build context", source)
		}
	}

	return sources, nil
}

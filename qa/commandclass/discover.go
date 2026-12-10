package commandclass

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Install is one command the Dockerfile installs into a PATH directory.
type Install struct {
	// Path is the normalised install path (Row.Path's form); an unresolved part keeps its
	// template text.
	Path string
	// Source is the file and line of the first instruction that installs it.
	Source string
}

// imagePathDirs are the PATH directories a command is completed from in the image.
var imagePathDirs = []string{"/usr/local/bin", "/usr/bin", "/bin"}

// OnPath says whether an install path lies in a PATH directory.
func OnPath(p string) bool {
	return slices.Contains(imagePathDirs, path.Dir(strings.TrimPrefix(p, ImagePrefix)))
}

// Discover reads every install route the gate knows in the Dockerfile: a COPY, an install, a
// redirect, a link or a tar -C into a PATH directory. The installs are sorted by path, each once
// with its first source.
func Discover(fsys fs.FS) ([]Install, error) {
	found := map[string]string{}
	add := func(p, src string) {
		if _, dup := found[p]; !dup {
			found[p] = src
		}
	}
	if err := discoverDockerfile(fsys, add); err != nil {
		return nil, err
	}
	out := make([]Install, 0, len(found))
	for p, src := range found {
		out = append(out, Install{Path: p, Source: src})
	}
	slices.SortFunc(out, func(a, b Install) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

var (
	pathDir     = `(/usr/local/s?bin|/usr/s?bin|/s?bin)`
	dockerDest  = regexp.MustCompile(`(?:^COPY\s.*\s|>\s*|\binstall\s.*\s|\bln\s+-s\S*\s+\S+\s+)"?(` + pathDir + `/[A-Za-z0-9_.${}-]+)"?`)
	dockerTarTo = regexp.MustCompile(`\btar\s.*-C\s+` + pathDir + `\s+([A-Za-z0-9_.-]+)`)
	// dockerFor is a shell for loop's head: its variable and its word list.
	dockerFor = regexp.MustCompile(`\bfor\s+([A-Za-z_][A-Za-z0-9_]*)\s+in\s+([^;]*?)\s*;\s*do\b`)
	// literalWord is a loop word the text alone determines: no expansion, glob or quote.
	literalWord = regexp.MustCompile(`^[A-Za-z0-9_.+/@:%=,-]+$`)
	dockerDone  = regexp.MustCompile(`(?:^|[\s;&|])done\b`)
)

// dockerLoop is a shell for loop over literal words, open from its head to its done.
type dockerLoop struct {
	name  string
	words []string
}

// newDockerLoop reads a loop head; a loop over anything but literal words is nil, so its
// variable stays template text in the dests it names.
func newDockerLoop(line string) *dockerLoop {
	m := dockerFor.FindStringSubmatch(line)
	if m == nil {
		return nil
	}
	words := strings.Fields(m[2])
	if len(words) == 0 {
		return nil
	}
	for _, w := range words {
		if !literalWord.MatchString(w) {
			return nil
		}
	}
	return &dockerLoop{name: m[1], words: words}
}

// expand is a dest once per word when it names the loop's variable, else the dest alone.
func (l *dockerLoop) expand(dest string) []string {
	braced, bare := "${"+l.name+"}", "$"+l.name
	if !strings.Contains(dest, bare) && !strings.Contains(dest, braced) {
		return []string{dest}
	}
	out := make([]string, 0, len(l.words))
	for _, w := range l.words {
		out = append(out, strings.ReplaceAll(strings.ReplaceAll(dest, braced, w), bare, w))
	}
	return out
}

func discoverDockerfile(fsys fs.FS, add func(p, src string)) error {
	lines, err := dockerfileLines(fsys)
	if err != nil {
		return err
	}
	var loop *dockerLoop
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		src := fmt.Sprintf("%s:%d", Dockerfile, i+1)
		if dockerFor.MatchString(line) {
			loop = newDockerLoop(line)
		}
		if m := dockerDest.FindStringSubmatch(line); m != nil {
			dests := []string{m[1]}
			if loop != nil {
				dests = loop.expand(m[1])
			}
			for _, d := range dests {
				add(ImagePrefix+d, src)
			}
		}
		if m := dockerTarTo.FindStringSubmatch(line); m != nil {
			add(ImagePrefix+m[1]+"/"+m[2], src)
		}
		if dockerDone.MatchString(line) || !strings.HasSuffix(line, `\`) {
			loop = nil
		}
	}
	return nil
}

// dockerfileLines is the Dockerfile's lines; none when the tree has no Dockerfile.
func dockerfileLines(fsys fs.FS) ([]string, error) {
	body, err := fs.ReadFile(fsys, Dockerfile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var lines []string
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		lines = append(lines, sc.Text())
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("%s: %w", Dockerfile, err)
	}
	return lines, nil
}

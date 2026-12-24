package commandclass

import (
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

// NpmTablePath declares the commands each npm package the ccy image installs globally puts on
// PATH (package, command; tab-separated). npm takes them from the package's bin map at build
// time, which the gate cannot ask on CI, so they are declared; a build of the image proves the
// declaration complete.
const NpmTablePath = "qa/command-classes-npm.tsv"

// npmBinDir is where a global npm install links a package's commands in the node image.
const npmBinDir = "/usr/local/bin"

// NpmLine is one command a package puts on PATH.
type NpmLine struct {
	Package, Command string
	Line             int
}

var (
	npmPackageShape = regexp.MustCompile(`^(@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*$`)
	npmCommandShape = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
)

// ParseNpm reads the npm table strictly: every line not blank and not a # comment is a package
// and a command, tab-separated, and no command is listed twice.
func ParseNpm(text string) ([]NpmLine, error) {
	var out []NpmLine
	seen := map[string]int{}
	for i, line := range strings.Split(text, "\n") {
		n := i + 1
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) != 2 || !npmPackageShape.MatchString(cols[0]) || !npmCommandShape.MatchString(cols[1]) {
			return nil, fmt.Errorf("%s line %d: want a package and a command, tab-separated: %q", NpmTablePath, n, line)
		}
		if first, dup := seen[cols[1]]; dup {
			return nil, fmt.Errorf("%s line %d: the command %s is already listed on line %d", NpmTablePath, n, cols[1], first)
		}
		seen[cols[1]] = n
		out = append(out, NpmLine{Package: cols[0], Command: cols[1], Line: n})
	}
	return out, nil
}

// NpmInstall is one package a global npm install in the Dockerfile installs.
type NpmInstall struct {
	Package, Source string
}

// DiscoverNpm reads each global npm install (`install`, `i` or `add`, with `-g` or `--global`)
// in the Dockerfile, its backslash continuations joined, and takes every argument that is not a
// flag as a package, a trailing @version stripped and a leading @scope/ kept; a word it cannot
// read as a package or a valueless flag is an error naming the line (npmGlobalPackages). The
// packages are sorted, each once with its first source.
func DiscoverNpm(fsys fs.FS) ([]NpmInstall, error) {
	lines, err := dockerfileLines(fsys)
	if err != nil {
		return nil, err
	}
	found := map[string]string{}
	for i := 0; i < len(lines); i++ {
		src := fmt.Sprintf("%s:%d", Dockerfile, i+1)
		joined := strings.TrimSpace(lines[i])
		for strings.HasSuffix(joined, `\`) && i+1 < len(lines) {
			i++
			joined = strings.TrimSuffix(joined, `\`) + " " + strings.TrimSpace(lines[i])
		}
		pkgs, err := npmGlobalPackages(joined)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", src, err)
		}
		for _, pkg := range pkgs {
			if _, dup := found[pkg]; !dup {
				found[pkg] = src
			}
		}
	}
	out := make([]NpmInstall, 0, len(found))
	for p, src := range found {
		out = append(out, NpmInstall{Package: p, Source: src})
	}
	slices.SortFunc(out, func(a, b NpmInstall) int { return strings.Compare(a.Package, b.Package) })
	return out, nil
}

// npmValuelessFlags are the npm install flags known to take no value, so the word after one is
// read as a package. Any other flag is refused unless written --name=value in one word: it may
// take the next word as its value (--prefix /x), which would otherwise be counted as a package.
var npmValuelessFlags = []string{"-g", "--global", "--no-fund", "--no-audit", "--ignore-scripts", "--force"}

// variableVersion is the one word holding a shell variable that is read, as written: a
// literally named package whose whole version is one variable, in double quotes so that the
// variable's value cannot split into further words.
var variableVersion = regexp.MustCompile(`^"(@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*@\$([A-Za-z_][A-Za-z0-9_]*|\{[A-Za-z_][A-Za-z0-9_]*\})"$`)

// npmGlobalPackages is the packages of each global npm install in one joined instruction. A
// flag the gate cannot tell takes no value, and a word holding a shell variable other than a
// variableVersion (its packages are not in the text), are refused rather than read.
func npmGlobalPackages(instruction string) ([]string, error) {
	var out []string
	for _, words := range shellCommands(instruction) {
		cmd := make([]string, len(words))
		for i, w := range words {
			cmd[i] = unquote(w)
		}
		if len(cmd) < 3 || cmd[0] != "npm" || !slices.Contains([]string{"install", "i", "add"}, cmd[1]) {
			continue
		}
		args := cmd[2:]
		if !slices.Contains(args, "-g") && !slices.Contains(args, "--global") {
			continue
		}
		for i, a := range args {
			switch {
			case strings.Contains(a, "$") && !variableVersion.MatchString(words[i+2]):
				return nil, fmt.Errorf("a global npm install names %q, a shell variable whose packages the gate cannot read; list the packages literally (only a whole version may be a variable, as \"name@${VERSION}\")", a)
			case slices.Contains(npmValuelessFlags, a), strings.HasPrefix(a, "--") && strings.Contains(a, "="):
			case strings.HasPrefix(a, "-"):
				return nil, fmt.Errorf("a global npm install passes %q, a flag the gate does not know takes no value; write its value as --name=value in one word", a)
			default:
				out = append(out, npmPackage(a))
			}
		}
	}
	return out, nil
}

// shellCommands splits one joined instruction at the shell's command separators into the
// words of each command, each as written, quotes kept.
func shellCommands(instruction string) [][]string {
	var out [][]string
	var cur []string
	flush := func() {
		if len(cur) > 0 {
			out = append(out, cur)
		}
		cur = nil
	}
	for _, w := range strings.Fields(instruction) {
		ends := strings.HasSuffix(w, ";")
		w = strings.TrimSuffix(w, ";")
		switch unquote(w) {
		case "&&", "||", "|", "RUN", "":
			flush()
			continue
		}
		cur = append(cur, w)
		if ends {
			flush()
		}
	}
	flush()
	return out
}

// unquote is a word without the quotes around it.
func unquote(word string) string {
	return strings.Trim(word, `"'`)
}

// npmPackage is a package argument without its @version: name@1 is name, @scope/name@^2 is
// @scope/name.
func npmPackage(arg string) string {
	if at := strings.LastIndex(arg, "@"); at > 0 {
		return arg[:at]
	}
	return arg
}

// CheckNpm turns each declared command of a package the Dockerfile installs into an install on
// the image's PATH, and finds each package installed with no command declared and each line
// whose package no global npm install installs.
func CheckNpm(lines []NpmLine, pkgs []NpmInstall) ([]Install, []string) {
	installed := map[string]string{}
	for _, p := range pkgs {
		installed[p.Package] = p.Source
	}
	declared := map[string]bool{}
	var installs []Install
	var findings []string
	for _, l := range lines {
		declared[l.Package] = true
		src, ok := installed[l.Package]
		if !ok {
			findings = append(findings, fmt.Sprintf(
				"%s line %d: no global npm install in %s installs the package %s; remove the line",
				NpmTablePath, l.Line, Dockerfile, l.Package))
			continue
		}
		installs = append(installs, Install{
			Path:   ImagePrefix + path.Join(npmBinDir, l.Command),
			Source: fmt.Sprintf("%s (npm %s)", src, l.Package),
		})
	}
	for _, p := range pkgs {
		if !declared[p.Package] {
			findings = append(findings, fmt.Sprintf(
				"%s: npm installs the package %s globally and %s declares none of its commands; add a line per command its bin map puts on PATH",
				p.Source, p.Package, NpmTablePath))
		}
	}
	return installs, findings
}

package commandclass

import (
	"bytes"
	"io/fs"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/LongTermSupport/lts-agentic-ccy/qa/internal/reporoot"
)

const header = "# path\tclass\tfamily\texempt\truntime\n"

func TestParseReadsRowsAndRefusesBadOnes(t *testing.T) {
	rows, err := Parse(header +
		"image:/usr/local/bin/ccy-claude\tBOTH\tccy\t-\t-\n" +
		"image:/usr/local/bin/wl-paste\tMACHINE\tccy\twraps the program of the same name\t-\n" +
		"image:/usr/local/bin/teamchat\tHUMAN\tteamchat\t-\tinternal/ccystart/ccystart.go\n")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[1].Exempt == "" || rows[2].Runtime == "" || rows[0].Family != "ccy" || rows[0].Line != 2 {
		t.Fatalf("rows read as %+v", rows)
	}
	for name, bad := range map[string]string{
		"columns":       "image:/usr/local/bin/x\tHUMAN\tfd\t-\n",
		"class":         "image:/usr/local/bin/x\tPERSON\tfd\t-\t-\n",
		"relative":      "image:bin/x\tHUMAN\tfd\t-\t-\n",
		"no image mark": "/usr/local/bin/x\tHUMAN\tfd\t-\t-\n",
		"a host home":   "~/.local/bin/x\tHUMAN\tfd\t-\t-\n",
		"no family":     "image:/usr/local/bin/_fd-x\tMACHINE\t-\t-\t-\n",
		"bad family":    "image:/usr/local/bin/_fd-x\tMACHINE\tF D\t-\t-\n",
		"duplicate":     "image:/usr/local/bin/x\tHUMAN\tfd\t-\t-\nimage:/usr/local/bin/x\tHUMAN\tfd\t-\t-\n",
		"empty exempt":  "image:/usr/local/bin/x\tMACHINE\tfd\t\t-\n",
		"trailing dir":  "image:/usr/local/bin/\tHUMAN\tfd\t-\t-\n",
		"unclean":       "image:/usr/local/../bin/x\tHUMAN\tfd\t-\t-\n",
		"blank runtime": "image:/usr/local/bin/x\tHUMAN\tfd\t-\t\n",
	} {
		if _, err := Parse(header + bad); err == nil {
			t.Errorf("%s: a bad table parsed", name)
		}
	}
}

const dockerfile = `FROM x
RUN tar -xzf /tmp/fzf.tar.gz -C /usr/local/bin fzf \
    && install -m 0755 /tmp/yq /usr/bin/yq
RUN printf 'x' \
        > /usr/local/bin/wl-paste \
    && /usr/bin/chromium --version \
    && rm -f /usr/local/bin/agent-browser \
    && for name in a b; do \
         ln -sf /opt/claude-yolo/refuse "/usr/local/bin/$name"; \
       done
RUN for tool in $TOOLS; do \
      ln -s /opt/x "/usr/local/bin/$tool"; \
    done
RUN for t in c; do ln -s /opt/x /usr/local/bin/${t}-tool; done
COPY y /usr/local/bin/$name-after
COPY z /opt/not-on-path/z
RUN npm install -g @scope/pkg@1.2 plain \
    && npm i --global other@^2 && npm install local-only
COPY entrypoint.sh /usr/local/bin/entrypoint.sh
COPY --from=ccy-builder /out/ccy-start-claude /usr/local/bin/_ccy-start-claude
`

func dockerFS(text string) fstest.MapFS {
	return fstest.MapFS{Dockerfile: {Data: []byte(text)}}
}

func TestDiscoverFindsEveryRouteOntoPath(t *testing.T) {
	installs, err := Discover(dockerFS(dockerfile))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, in := range installs {
		got = append(got, in.Path)
		if in.Source == "" {
			t.Errorf("%s has no source", in.Path)
		}
	}
	want := []string{
		"image:/usr/bin/yq",
		"image:/usr/local/bin/$name-after",
		"image:/usr/local/bin/$tool",
		"image:/usr/local/bin/_ccy-start-claude",
		"image:/usr/local/bin/a",
		"image:/usr/local/bin/b",
		"image:/usr/local/bin/c-tool",
		"image:/usr/local/bin/entrypoint.sh",
		"image:/usr/local/bin/fzf",
		"image:/usr/local/bin/wl-paste",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("installs:\n got %q\nwant %q", got, want)
	}
}

func TestDiscoverIsEmptyWithoutADockerfile(t *testing.T) {
	installs, err := Discover(fstest.MapFS{})
	if err != nil || len(installs) != 0 {
		t.Fatalf("read %+v, %v", installs, err)
	}
}

func TestDiscoverNpmReadsEachGlobalInstall(t *testing.T) {
	pkgs, err := DiscoverNpm(dockerFS(dockerfile))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range pkgs {
		got = append(got, p.Package+"@"+p.Source)
	}
	want := []string{
		"@scope/pkg@" + Dockerfile + ":17",
		"other@" + Dockerfile + ":17",
		"plain@" + Dockerfile + ":17",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("npm packages:\n got %q\nwant %q", got, want)
	}
}

// A word the gate cannot read as a package is refused, never counted as one: a flag that may
// take its value as the next word (--prefix /x), and a shell variable whose packages are unknown.
func TestDiscoverNpmRefusesAFlagValueAndAVariable(t *testing.T) {
	for name, run := range map[string]string{
		"a flag with a separate value": "RUN npm install -g --prefix /opt/x plain\n",
		"a short flag":                 "RUN npm install -g -C /opt/x plain\n",
		"a variable":                   "RUN npm install -g plain $EXTRA\n",
		"a braced variable":            "RUN npm i --global ${EXTRA}\n",
	} {
		_, err := DiscoverNpm(dockerFS(run))
		if err == nil || !strings.Contains(err.Error(), Dockerfile+":1") {
			t.Errorf("%s: read without a refusal naming the line: %v", name, err)
		}
	}
	pkgs, err := DiscoverNpm(dockerFS("RUN npm install -g --no-fund --loglevel=warn plain@1\n"))
	if err != nil || len(pkgs) != 1 || pkgs[0].Package != "plain" {
		t.Fatalf("a valueless flag and a --name=value flag: read as %+v, %v", pkgs, err)
	}
}

// The one variable read: the whole version of a literally named package, in double quotes. The
// package set is then in the text.
func TestDiscoverNpmReadsAVariableVersionOfALiteralPackage(t *testing.T) {
	for name, c := range map[string]struct{ run, pkg string }{
		"scoped, braced":      {`RUN npm install -g "@scope/pkg@${VERSION}"`, "@scope/pkg"},
		"plain, bare":         {`RUN npm i --global "plain@$VERSION"`, "plain"},
		"before a separator":  {`RUN npm add -g "plain@${V_2}"; true`, "plain"},
		"joined continuation": {"RUN npm install -g \\\n    \"plain@${VERSION}\"", "plain"},
	} {
		pkgs, err := DiscoverNpm(dockerFS(c.run + "\n"))
		if err != nil || len(pkgs) != 1 || pkgs[0].Package != c.pkg {
			t.Errorf("%s: read as %+v, %v", name, pkgs, err)
		}
	}
}

// Every other place for a variable stays refused: the package name, a URL, an unnamed package, a
// flag, a version only partly or conditionally variable, and a word the shell may split.
func TestDiscoverNpmRefusesEveryOtherVariable(t *testing.T) {
	for name, word := range map[string]string{
		"a variable name":                   `"${PKG}@1.0"`,
		"a variable name and version":       `"${PKG}@${V}"`,
		"a variable in the name":            `"pre-${PKG}@${V}"`,
		"a variable scoped name":            `"@scope/${PKG}@${V}"`,
		"a variable scope":                  `"@${SCOPE}/pkg@${V}"`,
		"an unnamed package":                `"${SPEC}"`,
		"a version with no package":         `"@${V}"`,
		"a variable URL":                    `"${URL}"`,
		"a URL holding a variable":          `"https://host.example/pkg-${V}.tgz"`,
		"a URL with a user part":            `"https://user@${HOST}"`,
		"a URL as the version":              `"pkg@https://host.example/${V}.tgz"`,
		"a git URL as the version":          `"pkg@git+https://host.example/x#${V}"`,
		"an alias to a variable package":    `"pkg@npm:${PKG}"`,
		"a range":                           `"pkg@^${V}"`,
		"a suffix after the variable":       `"pkg@${V}.1"`,
		"two variables":                     `"pkg@${V}${W}"`,
		"two versions":                      `"pkg@1@${V}"`,
		"a default":                         `"pkg@${V:-latest}"`,
		"a command substitution":            `"pkg@$(cat /v)"`,
		"an escaped variable":               `"pkg@\${V}"`,
		"an unmatched brace":                `"pkg@${V"`,
		"an unquoted version":               `pkg@${V}`,
		"a single-quoted version":           `'pkg@${V}'`,
		"a half-quoted version":             `"pkg@${V}`,
		"text after the closing quote":      `"pkg@${V}"x`,
		"a quoted list":                     `"other pkg@${V}"`,
		"a variable flag value":             `"--registry=${URL}"`,
		"a second, unnamed variable":        `"pkg@${V}" $EXTRA`,
		"a variable after an allowed word":  `"pkg@${V}" "${SPEC}"`,
	} {
		_, err := DiscoverNpm(dockerFS("RUN npm install -g " + word + "\n"))
		if err == nil || !strings.Contains(err.Error(), Dockerfile+":1") || !strings.Contains(err.Error(), "shell variable") {
			t.Errorf("%s (%s): not refused as a variable naming the line: %v", name, word, err)
		}
	}
}

func TestParseNpmRefusesABadLine(t *testing.T) {
	lines, err := ParseNpm("# package\tcommand\n@scope/pkg\tpkg\nplain\tplain\n")
	if err != nil || len(lines) != 2 || lines[0].Package != "@scope/pkg" || lines[1].Line != 3 {
		t.Fatalf("read as %+v, %v", lines, err)
	}
	for name, bad := range map[string]string{
		"one column":   "plain\n",
		"three":        "plain\tplain\tx\n",
		"upper case":   "Plain\tplain\n",
		"dup command":  "a\tx\nb\tx\n",
		"spaced name":  "a\tx y\n",
		"empty column": "\tx\n",
	} {
		if _, err := ParseNpm(bad); err == nil {
			t.Errorf("%s: a bad npm table parsed", name)
		}
	}
}

// The red/green proof of the npm declaration: an installed package with no line, and a line
// whose package is no longer installed, are each a finding; declared, the commands are installs.
func TestCheckNpmIsRedOnAnUndeclaredPackageAndAStaleLine(t *testing.T) {
	pkgs := []NpmInstall{{Package: "@scope/pkg", Source: "Dockerfile:1"}, {Package: "plain", Source: "Dockerfile:2"}}
	lines, err := ParseNpm("@scope/pkg\tpkg\n@scope/pkg\tpkg-server\ngone\tgone\n")
	if err != nil {
		t.Fatal(err)
	}
	installs, findings := CheckNpm(lines, pkgs)
	text := strings.Join(findings, "\n")
	if len(findings) != 2 ||
		!strings.Contains(text, NpmTablePath+" line 3: no global npm install in "+Dockerfile+" installs the package gone") ||
		!strings.Contains(text, "Dockerfile:2: npm installs the package plain globally and "+NpmTablePath+" declares none") {
		t.Fatalf("red: findings\n%s", text)
	}
	if len(installs) != 2 || installs[0].Path != "image:/usr/local/bin/pkg" || installs[1].Source != "Dockerfile:1 (npm @scope/pkg)" {
		t.Fatalf("installs %+v", installs)
	}

	lines, err = ParseNpm("@scope/pkg\tpkg\nplain\tplain\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, findings = CheckNpm(lines, pkgs); len(findings) != 0 {
		t.Fatalf("green: findings %q", findings)
	}
}

// The red/green proof of the runtime column: a row naming a file that does not link its path, or
// a file that is not there, is a finding; the file holding the path is green.
func TestCheckRuntimeIsRedOnALinkerThatDoesNotLinkTheRow(t *testing.T) {
	rows, err := Parse(header +
		"image:/usr/local/bin/teamchat\tBOTH\tteamchat\t-\tsrc/start.go\n" +
		"image:/usr/local/bin/ghost\tHUMAN\tfd\t-\tsrc/gone.sh\n")
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{
		"src/start.go": {Data: []byte(`Link: "/usr/local/bin/teamchat-renamed",`)},
	}
	findings, err := CheckRuntime(fsys, rows)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(findings, "\n")
	if len(findings) != 2 ||
		!strings.Contains(text, "image:/usr/local/bin/teamchat: the runtime column names src/start.go, which does not link /usr/local/bin/teamchat;") ||
		!strings.Contains(text, "image:/usr/local/bin/ghost: the runtime column names src/gone.sh, which does not exist") {
		t.Fatalf("red: findings\n%s", text)
	}
	fsys["src/start.go"] = &fstest.MapFile{Data: []byte(`Link: "/usr/local/bin/teamchat",`)}
	fsys["src/gone.sh"] = &fstest.MapFile{Data: []byte(`ln -s x /usr/local/bin/ghost`)}
	if findings, err = CheckRuntime(fsys, rows); err != nil || len(findings) != 0 {
		t.Fatalf("green: %q, %v", findings, err)
	}
}

// Gate joins the readings: the npm table's commands are installs matched to rows, and a table
// with an npm package undeclared is red before the rows are even judged.
func TestGateJoinsTheNpmDeclarationAndTheRuntimeCheck(t *testing.T) {
	fsys := dockerFS("FROM x\nRUN npm install -g plain\n")
	rows, err := Parse(header + "image:/usr/local/bin/plain\tHUMAN\t-\t-\t-\n")
	if err != nil {
		t.Fatal(err)
	}
	res, _, err := Gate(fsys, rows)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(res.Findings, "\n")
	if !strings.Contains(text, "npm installs the package plain globally") || !strings.Contains(text, "image:/usr/local/bin/plain: no install of it was found") {
		t.Fatalf("red without the npm table:\n%s", text)
	}
	fsys[NpmTablePath] = &fstest.MapFile{Data: []byte("plain\tplain\n")}
	res, installs, err := Gate(fsys, rows)
	if err != nil || len(res.Findings) != 0 || len(installs) != 1 || res.Matched != 1 {
		t.Fatalf("green: %q installs %+v matched %d, %v", res.Findings, installs, res.Matched, err)
	}
	fsys[NpmTablePath] = &fstest.MapFile{Data: []byte("plain\n")}
	if _, _, err := Gate(fsys, rows); err == nil {
		t.Fatal("a malformed npm table was read")
	}
}

func TestCheckHoldsEachInstallToItsRow(t *testing.T) {
	rows, err := Parse(header +
		"image:/usr/local/bin/wl-paste\tMACHINE\tccy\twraps the program of the same name\t-\n" +
		"image:/usr/local/bin/_ccy-start-claude\tMACHINE\tccy\t-\t-\n" +
		"image:/usr/local/bin/_wsi-start\tMACHINE\tccy\t-\t-\n" +
		"image:/usr/local/bin/ccy-defect-report\tMACHINE\tccy\t-\t-\n" +
		"image:/usr/local/bin/_agent\tHUMAN\tfd\t-\t-\n" +
		"image:/usr/local/bin/teamchat\tHUMAN\tteamchat\t-\tinternal/ccystart/ccystart.go\n" +
		"image:/usr/local/bin/gone\tHUMAN\tfd\t-\t-\n")
	if err != nil {
		t.Fatal(err)
	}
	installs := []Install{
		{Path: "image:/usr/local/bin/wl-paste", Source: "Dockerfile:3"},
		{Path: "image:/usr/local/bin/_ccy-start-claude", Source: "Dockerfile:4"},
		{Path: "image:/usr/local/bin/_wsi-start", Source: "Dockerfile:5"},
		{Path: "image:/usr/local/bin/ccy-defect-report", Source: "Dockerfile:6"},
		{Path: "image:/usr/local/bin/_agent", Source: "Dockerfile:7"},
		{Path: "image:/usr/local/bin/new-one", Source: "Dockerfile:8"},
	}
	res := Check(rows, installs)
	text := strings.Join(res.Findings, "\n")
	for _, want := range []string{
		"image:/usr/local/bin/ccy-defect-report: a MACHINE command on PATH without the _ccy- prefix",
		"image:/usr/local/bin/_agent: a HUMAN command",
		"image:/usr/local/bin/_wsi-start: a MACHINE command on PATH without the _ccy- prefix",
		"image:/usr/local/bin/new-one (Dockerfile:8): installed onto PATH but not in " + TablePath,
		"image:/usr/local/bin/gone: no install of it was found",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("findings lack %q:\n%s", want, text)
		}
	}
	if len(res.Findings) != 5 {
		t.Errorf("want 5 findings, got %d:\n%s", len(res.Findings), text)
	}
	if res.Matched != 5 || res.Discoverable != 6 {
		t.Errorf("coverage %d of %d", res.Matched, res.Discoverable)
	}
}

// The red/green proof of the name rule: an unprefixed MACHINE install fails; the same tree with
// it renamed passes.
func TestRunIsRedOnAnUnprefixedMachineCommandAndGreenOnceRenamed(t *testing.T) {
	install := "FROM x\nCOPY a /usr/local/bin/NAME\n"
	fsys := fstest.MapFS{
		Dockerfile: {Data: []byte(strings.Replace(install, "NAME", "fetch-age", 1))},
		TablePath:  {Data: []byte(header + "image:/usr/local/bin/fetch-age\tMACHINE\tgit\t-\t-\n")},
	}
	var out, errOut bytes.Buffer
	if code := Run(fsys, &out, &errOut); code != ExitFailed || !strings.Contains(errOut.String(), "without the _git- prefix") {
		t.Fatalf("red: exit %d\n%s%s", code, out.String(), errOut.String())
	}

	fsys[Dockerfile] = &fstest.MapFile{Data: []byte(strings.Replace(install, "NAME", "_git-fetch-age", 1))}
	fsys[TablePath] = &fstest.MapFile{Data: []byte(header + "image:/usr/local/bin/_git-fetch-age\tMACHINE\tgit\t-\t-\n")}
	out.Reset()
	errOut.Reset()
	if code := Run(fsys, &out, &errOut); code != ExitOK || !strings.Contains(out.String(), "COMMAND-CLASS-OK") || !strings.Contains(out.String(), "COVERAGE: 1 of 1") {
		t.Fatalf("green: exit %d\n%s%s", code, out.String(), errOut.String())
	}
}

func TestRunCannotJudgeWithoutATable(t *testing.T) {
	var out, errOut bytes.Buffer
	if code := Run(fstest.MapFS{}, &out, &errOut); code != ExitCannotRun || !strings.Contains(errOut.String(), TablePath) {
		t.Fatalf("no table: %d %s %s", code, out.String(), errOut.String())
	}
	errOut.Reset()
	fsys := fstest.MapFS{TablePath: {Data: []byte("not a row\n")}}
	if code := Run(fsys, &out, &errOut); code != ExitCannotRun {
		t.Fatalf("bad table: %d %s", code, errOut.String())
	}
}

// The gate is blocking, so the real tree must be green, and the same tree with one unprefixed
// MACHINE install added (its row declared, as a new command takes) must be red on that one.
func TestTheRepositoryIsGreenAndOneUnprefixedMachineInstallTurnsItRed(t *testing.T) {
	fsys := os.DirFS(reporoot.Dir(t))
	body, err := fs.ReadFile(fsys, TablePath)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := Parse(string(body))
	if err != nil {
		t.Fatal(err)
	}
	res, installs, err := Gate(fsys, rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 0 {
		t.Fatalf("the repository is red:\n%s", strings.Join(res.Findings, "\n"))
	}
	if res.Matched == 0 || len(installs) == 0 {
		t.Fatalf("the gate found nothing to judge: %+v, %d installs", res, len(installs))
	}
	const added = "image:/usr/local/bin/fd-added-helper"
	withAdded, err := Parse(string(body) + added + "\tMACHINE\tfd\t-\t-\n")
	if err != nil {
		t.Fatal(err)
	}
	res = Check(withAdded, append(installs, Install{Path: added, Source: Dockerfile + ":1"}))
	if len(res.Findings) != 1 || !strings.Contains(res.Findings[0], added+": a MACHINE command on PATH without the _fd- prefix") {
		t.Fatalf("the added install read as:\n%s", strings.Join(res.Findings, "\n"))
	}
}

package ccylaunch

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
	"github.com/LongTermSupport/lts-agentic-go-kit/term"
)

// F11, `--token-usage [--json]`: the usage of every token as the token menu's bars or one JSON
// document (the document _wsi-claude-token parses), read from the API's rate-limit headers by
// one small request per account unless the cache (the format the token menu reads too) holds a
// fresh answer.

const (
	usageFlag       = "--token-usage"
	usageNoResponse = "000"
	usageJSONOption = "--json"
	usageCurl       = "curl"
	usagePrefix     = "ccy --token-usage: "
	usageFeedBefore = `header = "Authorization: Bearer `
	usageFeedAfter  = "\"\n"
	usageScaleFrac  = "fraction"
	// defaultUsageEndpoint is the API the usage reader and the token check ask.
	defaultUsageEndpoint = "https://api.anthropic.com/v1/messages"
	curlHeader           = "--header"
	jsonNull             = "null"
	tempPrefix           = "tmp."
	// maxTempTries bounds the search for a temporary name that does not hold the token
	// (readToken has refused a token the fixed part of every name holds).
	maxTempTries  = 64
	minutesBelow  = 5400
	hoursBelow    = 172800
	secondsPerMin = 60
	secondsPerHr  = 3600
	secondsPerDay = 86400
	fractionLimit = 2
	percentLimit  = 200
	percentOfOne  = 100
)

var (
	usageTTLText = regexp.MustCompile(`^[0-9]+$`)
	usageNumber  = regexp.MustCompile(`^[0-9]+(\.[0-9]+)?$`)
	usageEpoch   = regexp.MustCompile(`^[0-9]+$`)
	usageStatus  = regexp.MustCompile(`^[1-9][0-9]{2}$`)
	usageHeader  = regexp.MustCompile(`^[Aa]nthropic-[Rr]atelimit-unified-`)
	nonZeroDigit = regexp.MustCompile(`[1-9]`)
)

// usageSettings are the CCY_USAGE_* settings as the bash reads them, ${NAME:-default}.
type usageSettings struct {
	endpoint, model, timeout, connect, ttlText, scale string
	ttl                                               int64
	off                                               bool
}

// usageName is one row: a token name, the file a launch uses, the later files of the name it
// shadows, and the token, read when the file is one a launch takes.
type usageName struct {
	name, file, expires string
	shadows             []string
	valid               bool
	token               *execx.Secret
}

// usageRow is what the cache says of one name.
type usageRow struct {
	status, reason, code, p5, p7, r5, r7, claim, http, fetched string
	warn                                                       []string
	// no5h is the operator's declaration that this token's account has no 5-hour window, and
	// none5h that the API sent no 5-hour figure and the declaration accounted for it: a figure
	// sent badly is neither.
	no5h, none5h bool
	// extra is what the cache entry's optional fifth line says: the overage state and whether the
	// weekly warning mark is past.
	extra usageExtra
	// retryAt is the epoch a refused token may be tried again, "" when it is not held back.
	retryAt string
}

// no5hDeclarationFile is the operator's list of the tokens whose account has no 5-hour window:
// one name a line. The tier is not readable from a stored token, so it is declared. It lives in
// ccy's configuration directory, where a seat can be given the right to write it; the token
// directory, which no seat may write, is read only when the configuration directory has none.
const no5hDeclarationFile = "no-5h-window"

// usageSuccess is the status of a reply that answered the question. Anything else refused it,
// and what a refusal leaves out says nothing of the account.
var usageSuccess = regexp.MustCompile(`^2[0-9]{2}$`)

// configDir is ccy's configuration directory: under XDG_CONFIG_HOME, else under HOME.
// It is "" when neither names an absolute directory, since a relative one would read a file
// from wherever ccy was started.
func (f Front) configDir() string {
	base := f.getenv("XDG_CONFIG_HOME")
	if base == "" {
		home := f.getenv("HOME")
		if !filepath.IsAbs(home) {
			return ""
		}
		base = filepath.Join(home, ".config")
	}
	if !filepath.IsAbs(base) {
		return ""
	}
	return filepath.Join(base, "ccy")
}

// no5hKey is the JSON member that names a declared token, and nothing for any other, so the
// report of a token that is not declared is exactly what it was.
func no5hKey(row usageRow) string {
	if row.no5h {
		return `, "no_5h_window": true`
	}
	return ""
}

// readDeclaration reads the declaration: absent is none declared, and one that cannot be read is
// why the report stops, never read as none declared.
func (r *usageReport) readDeclaration() string {
	dir := r.f.configDir()
	if dir == "" {
		return "cannot place the declaration: XDG_CONFIG_HOME or HOME must be an absolute directory"
	}
	current := filepath.Join(dir, no5hDeclarationFile)
	deprecated := filepath.Join(r.dir, no5hDeclarationFile)
	data, err := rootfs.ReadFile(current)
	switch {
	case err == nil:
		r.no5h = declaredNames(data)
		return r.noteDeprecated(deprecated, current)
	case !fsx.Absent(err):
		return "cannot read " + current + ": " + err.Error()
	}
	data, err = rootfs.ReadFile(deprecated)
	if fsx.Absent(err) {
		return ""
	}
	if err != nil {
		return "cannot read " + deprecated + ": " + err.Error()
	}
	r.no5h = declaredNames(data)
	return r.say(deprecated + " is deprecated: the declaration is read from " + current + " now, and the token directory only until the next release; move it there")
}

// noteDeprecated says, when the deprecated file is also there, that it is ignored; "" or why the
// note or the look could not be made.
func (r *usageReport) noteDeprecated(deprecated, current string) string {
	_, err := os.Stat(deprecated)
	if fsx.Absent(err) {
		return ""
	}
	if err != nil {
		return "cannot read " + deprecated + ": " + err.Error()
	}
	return r.say(deprecated + " is deprecated and ignored, because " + current + " exists; remove it")
}

// say writes one line to stderr, so the JSON on stdout stays one document; "" or why it could not.
func (r *usageReport) say(line string) string {
	var p term.Printer
	p.Print(r.f.Stderr, usagePrefix+line+"\n")
	if err := p.Err(); err != nil {
		return "could not write: " + err.Error()
	}
	return ""
}

// declaredNames is the set of token names a declaration lists, one a line.
func declaredNames(data []byte) map[string]bool {
	names := map[string]bool{}
	for line := range strings.SplitSeq(string(data), "\n") {
		if name := strings.TrimSpace(line); name != "" {
			names[name] = true
		}
	}
	return names
}

// usageReport is one --token-usage run.
type usageReport struct {
	f                  Front
	s                  usageSettings
	dir, cacheDir, tmp string
	now                time.Time
	today, err         string
	// errForwarded is what the JSON says in place of err, when err's words name a path.
	errForwarded     string
	json             bool
	listNames, shape bool
	log              namesLog
	no5h             map[string]bool
	names            []usageName
	rows             []usageRow
}

// tokenUsage is F11: what it cannot read is refused before anything is written.
func (f Front) tokenUsage(ctx context.Context) term.ExitCode {
	r := usageReport{f: f}
	for _, arg := range f.Args[1:] {
		switch arg {
		case usageJSONOption:
			r.json = true
		case usageNamesOption:
			r.listNames = true
		case usageShapeOption:
			r.shape = true
		default:
			return f.usageRefusal("unknown option " + arg)
		}
	}
	if r.json && r.listNames {
		return f.usageRefusal(usageNamesOption + " and " + usageJSONOption + " are not asked together")
	}
	if r.shape && !r.listNames {
		return f.usageRefusal(usageShapeOption + " goes with " + usageNamesOption)
	}
	if why := r.prepare(); why != "" {
		return f.fail(usagePrefix + why)
	}
	if code := r.fetchAll(ctx); code != term.ExitOK {
		return code
	}
	if r.listNames {
		return r.printNames()
	}
	r.readRows()
	return r.print()
}

// usageRefusal is a usage error of --token-usage: why, and the usage.
func (f Front) usageRefusal(why string) term.ExitCode {
	var p term.Printer
	p.Print(f.Stderr, usagePrefix+why+" (usage: ccy --token-usage [--json | --names [--shape]])\n")
	if p.Err() != nil {
		return term.ExitFailure
	}
	return term.ExitUsage
}

// fetchAll says what it is about to ask (in the table's run) and asks it: a failure's exit code.
func (r *usageReport) fetchAll(ctx context.Context) term.ExitCode {
	fetch := r.toFetch()
	if len(fetch) == 0 {
		return term.ExitOK
	}
	if !r.json {
		var p term.Printer
		p.Print(r.f.Stderr, fmt.Sprintf("Reading usage for %d account(s): 1 small API call each, unless read in the last %s seconds...\n", len(fetch), r.s.ttlText))
		if err := p.Err(); err != nil {
			return r.f.fail(usagePrefix + "could not write: " + err.Error())
		}
	}
	if err := r.prime(ctx, fetch); err != nil {
		return r.f.fail(usagePrefix + err.Error())
	}
	return term.ExitOK
}

// usageSettings reads the settings, or why one is refused.
func (f Front) usageSettings() (usageSettings, string) {
	or := func(name, def string) string {
		if v := f.getenv(name); v != "" {
			return v
		}
		return def
	}
	s := usageSettings{
		endpoint: or("CCY_USAGE_ENDPOINT", defaultUsageEndpoint),
		model:    or("CCY_USAGE_MODEL", "claude-haiku-4-5-20251001"),
		timeout:  or("CCY_USAGE_TIMEOUT", "20"),
		connect:  or("CCY_USAGE_CONNECT_TIMEOUT", "5"),
		ttlText:  or("CCY_USAGE_TTL", "900"),
		scale:    or("CCY_USAGE_SCALE", usageScaleFrac),
		off:      or("CCY_TOKEN_USAGE", "1") == "0",
	}
	for _, v := range []string{s.endpoint, s.model, s.timeout, s.connect, s.scale} {
		if !printableASCII(v) {
			return s, "a CCY_USAGE_ setting is not printable ASCII"
		}
	}
	ttl, err := strconv.ParseInt(s.ttlText, 10, 64)
	if !usageTTLText.MatchString(s.ttlText) || err != nil {
		return s, "CCY_USAGE_TTL is not a whole number of seconds"
	}
	s.ttl = ttl
	return s, ""
}

// prepare reads the settings and the pool, and checks every file the run will read, before
// anything is written: why the run is refused, or "".
func (r *usageReport) prepare() string {
	s, why := r.f.usageSettings()
	if why != "" {
		return why
	}
	r.s = s
	r.tmp = r.f.getenv("TMPDIR")
	if r.tmp == "" {
		r.tmp = "/tmp"
	}
	r.now = r.f.clock().Now()
	r.today = r.now.Format(time.DateOnly)
	r.dir = r.f.tokenDir()
	r.cacheDir = filepath.Dir(r.dir) + "/usage-cache"
	curl := r.f.curlProblem()
	// A failed lookup's own words name the PATH entry, which can be under the install's home.
	if curl != "" && curl != usageNeedsCurl && !s.off {
		r.errForwarded = "could not look for " + usageCurl + " (run without --json to see why)"
	}
	switch {
	case s.off:
		r.err = "usage reading is turned off (CCY_TOKEN_USAGE=0)"
	case curl != "":
		r.err = curl
	default:
		there, err := isDir(r.dir)
		if err != nil {
			return err.Error()
		}
		if !there {
			r.err = "no token directory at " + r.dir + " (create a token with: ccy --create-token)"
			break
		}
		if why := r.readNames(); why != "" {
			return why
		}
		if len(r.names) == 0 {
			r.err = "no tokens in " + r.dir + " (create one with: ccy --create-token)"
		}
	}
	return r.checkFetch()
}

const usageNeedsCurl = "needs curl (run play-claude-yolo.yml)"

// curlProblem is why the usage reading cannot use curl, or "": it is not on PATH, or the lookup
// itself failed (a PATH entry that cannot be looked at), which is a different fact.
func (f Front) curlProblem() string {
	_, err := f.LookPath(usageCurl)
	switch {
	case err == nil:
		return ""
	case errors.Is(err, exec.ErrNotFound):
		return usageNeedsCurl
	default:
		return fmt.Sprintf("could not look for %s: %v", usageCurl, err)
	}
}

// isDir is whether path is a directory. A path that is not there is false; one that cannot be
// looked at is an error, never "not there".
func isDir(path string) (bool, error) {
	info, err := os.Stat(path)
	if fsx.Absent(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("cannot look at %s: %w", path, err)
	}
	return info.IsDir(), nil
}

// readNames is the pool as a launch groups it: one name per first file of the name, in byte
// order, and the later files of the name as its shadows. A file with no date in its name is
// listed, and never launched with or read.
func (r *usageReport) readNames() string {
	files, _, why := tokenGlob(r.dir, isTokenFile)
	if why != "" {
		return why
	}
	at := map[string]int{}
	for _, fn := range files {
		var expires string
		if m := bashDate.FindStringSubmatch(fn); m != nil {
			expires = m[1]
		}
		name := bashName(fn)
		if i, seen := at[name]; seen {
			r.names[i].shadows = append(r.names[i].shadows, fn)
			continue
		}
		at[name] = len(r.names)
		r.names = append(r.names, usageName{name: name, file: fn, expires: expires, valid: expires > r.today})
	}
	return r.readDeclaration()
}

// checkFetch reads the token of every name a launch could use, and every cache entry the run
// reads: why one is refused, or "".
func (r *usageReport) checkFetch() string {
	if len(r.toFetch()) == 0 {
		return ""
	}
	info, err := os.Lstat(r.cacheDir)
	if err != nil && !fsx.Absent(err) {
		return "cannot look at " + r.cacheDir + ": " + err.Error()
	}
	if err == nil && !info.IsDir() {
		return "the usage cache is not a directory"
	}
	for _, i := range r.toFetch() {
		n := &r.names[i]
		if why := r.readToken(n); why != "" {
			return why
		}
		if _, _, why := r.entry(n.name); why != "" {
			return why
		}
	}
	return ""
}

// readToken is the token file's text as a secret (none when it is empty), or why it is
// refused: unreadable, holding a NUL, or a token that curl's fixed arguments or the start of
// every temporary name hold (a junk file such as "on"), which execx refuses to send.
func (r *usageReport) readToken(n *usageName) string {
	raw, err := os.ReadFile(filepath.Join(r.dir, n.file))
	if err != nil {
		return "a token file cannot be read: " + n.file
	}
	if bytes.IndexByte(raw, 0) >= 0 {
		return "a token file holds a NUL: " + n.file
	}
	token := strings.TrimRight(string(raw), "\n")
	if token == "" {
		return ""
	}
	start := tempStart(r.tmp)
	for _, word := range r.curlArgs(start, start) {
		if strings.Contains(word, token) {
			return "a curl argument would hold the token of " + n.file
		}
	}
	secret, err := execx.NewSecret("CCY_USAGE_TOKEN", token)
	if err != nil {
		return err.Error()
	}
	n.token = &secret
	return ""
}

func (r *usageReport) toFetch() []int {
	var fetch []int
	for i, n := range r.names {
		if n.valid {
			fetch = append(fetch, i)
		}
	}
	return fetch
}

func (r *usageReport) entryPath(name string) string {
	return filepath.Join(r.cacheDir, name+".result")
}

// entry is the cache entry of name split into lines and its file info (both nil when there is
// none), or why the bash could read it otherwise: not a regular file, or a byte outside
// printable ASCII.
func (r *usageReport) entry(name string) ([]string, os.FileInfo, string) {
	path := r.entryPath(name)
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, ""
	}
	if err != nil {
		return nil, nil, "a usage cache entry cannot be looked at: " + name + ": " + err.Error()
	}
	if !info.Mode().IsRegular() {
		return nil, nil, "a usage cache entry is not a regular file: " + name
	}
	raw, err := rootfs.ReadFile(path)
	if err != nil {
		return nil, nil, "a usage cache entry cannot be read: " + name
	}
	if !cacheText(raw) {
		return nil, nil, "a usage cache entry is not printable ASCII: " + name
	}
	return strings.Split(string(raw), "\n"), info, ""
}

// line is the i'th line, "" past the end, as ${entry[i]:-}.
func line(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return ""
}

// prime is usage_prime_cache: every name of fetch whose entry is not fresh for its file is
// asked of the API, in parallel.
func (r *usageReport) prime(ctx context.Context, fetch []int) error {
	if err := os.MkdirAll(r.cacheDir, dirMode); err != nil {
		return err
	}
	if err := os.Chmod(r.cacheDir, dirMode); err != nil {
		return err
	}
	now := r.f.clock().Now()
	errs := make([]error, len(r.names))
	var wg sync.WaitGroup
	for _, i := range fetch {
		n := r.names[i]
		// The names are of this answer, so a fresh cache entry is no reason to skip the call.
		if (!r.listNames && r.fresh(n, now)) || n.token == nil {
			continue
		}
		wg.Go(func() { errs[i] = r.fetch(ctx, n) })
	}
	wg.Wait()
	return errors.Join(errs...)
}

const (
	dirMode  = 0o700
	fileMode = 0o600
)

// fresh reports whether name's entry was read with this very file within the TTL.
func (r *usageReport) fresh(n usageName, now time.Time) bool {
	lines, info, why := r.entry(n.name)
	// A failed read (000) is never fresh: the next read asks again rather than repeat it.
	if why != "" || line(lines, 0) != n.file || line(lines, 1) == usageNoResponse {
		return false
	}
	age := now.Unix() - r.f.clock().ModTime(info).Unix()
	return age >= 0 && age < r.s.ttl
}

// fetch is _usage_fetch_one and the worker's publication: one request, its status and figures
// written as name's entry. A temporary name that happens to hold the token is refused by the
// runner before curl starts, and the request is made again with new names.
func (r *usageReport) fetch(ctx context.Context, n usageName) error {
	for range maxTempTries {
		err := r.fetchVia(ctx, n)
		if !errors.Is(err, execx.ErrSecretInArgv) {
			return err
		}
	}
	return errors.New("every temporary name held the token of " + n.file)
}

func (r *usageReport) fetchVia(ctx context.Context, n usageName) error {
	hdr, err := r.makeTemp()
	if err != nil {
		return err
	}
	body, err := r.makeTemp()
	if err != nil {
		return errors.Join(err, fsx.RemoveIfPresent(hdr))
	}
	return errors.Join(r.ask(ctx, n, hdr, body), fsx.RemoveIfPresent(hdr), fsx.RemoveIfPresent(body))
}

// makeTemp is a new empty file of mode 0600 in TMPDIR, named tmp. and digits (D6).
func (r *usageReport) makeTemp() (string, error) {
	create := r.f.CreateTemp
	if create == nil {
		create = os.CreateTemp
	}
	file, err := create(r.tmp, tempPrefix)
	if err != nil {
		return "", err
	}
	return file.Name(), file.Close()
}

// tempStart is the start of every temporary name in dir: dir and the prefix joined as
// os.CreateTemp joins them, uncleaned, so a check of the names holds for the names made.
func tempStart(dir string) string {
	if strings.HasSuffix(dir, "/") {
		return dir + tempPrefix
	}
	return dir + "/" + tempPrefix
}

// usageRequest is the smallest request the API answers with the token's verdict and usage.
func usageRequest(model string) string {
	return `{"model":"` + model + `","max_tokens":1,"messages":[{"role":"user","content":"."}]}`
}

// curlArgs is curl's argv: the settings, the header and body files, and never the token.
func (r *usageReport) curlArgs(hdr, body string) []string {
	data := usageRequest(r.s.model)
	return []string{
		"--config", "-", "--silent", "--show-error", "--request", "POST",
		curlHeader, "content-type: application/json",
		curlHeader, "anthropic-version: 2023-06-01",
		curlHeader, "anthropic-beta: oauth-2025-04-20",
		"--data", data, "--dump-header", hdr,
		"--connect-timeout", r.s.connect, "--max-time", r.s.timeout,
		"--output", body, "--write-out", "%{http_code}", r.s.endpoint,
	}
}

func (r *usageReport) ask(ctx context.Context, n usageName, hdr, body string) error {
	res, err := r.f.Runner.Run(ctx, execx.Cmd{
		Name: usageCurl, Args: r.curlArgs(hdr, body),
		Feed: &execx.Feed{Secret: *n.token, Before: usageFeedBefore, After: usageFeedAfter},
	})
	code, cause := usageNoResponse, ""
	switch {
	case errors.Is(err, execx.ErrSecretInArgv):
		return err
	case err == nil:
		// As $(...) gives it: NULs dropped, trailing newlines removed.
		code = strings.TrimRight(strings.ReplaceAll(string(res.Stdout), "\x00", ""), "\n")
	default:
		// curl's exit code and words (an execx.ExitError), or why it could not run: the
		// entry's fourth line, so a failed read says what failed.
		cause = usageCause(err)
	}
	raw, readErr := rootfs.ReadFile(hdr)
	if readErr != nil {
		return readErr
	}
	if r.listNames {
		r.noteNames(n.name, raw, body)
	}
	content := n.file + "\n" + code + "\n" + usageRecord(raw) + "\n" + cause + "\n"
	if extras := usageExtras(raw); extras != "" {
		content += extras + "\n"
	}
	path := r.entryPath(n.name)
	if err := fsx.WriteAtomic(path, "usage cache entry", []byte(content), fileMode); err != nil {
		return err
	}
	return os.Chmod(path, fileMode)
}

// usageCause is a failed run's error as one line of printable ASCII, the cache's text.
func usageCause(err error) string {
	var b strings.Builder
	for _, c := range []byte(err.Error()) {
		switch {
		case c == '\n' || c == '\r' || c == '\t':
			b.WriteByte(' ')
		case c >= ' ' && c < 0x7f:
			b.WriteByte(c)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

// usageRecord is _usage_extract: the figures of the dumped headers as one record,
// u5 TAB r5 TAB u7 TAB r7 TAB claim, "" when neither bucket was sent. A rate-limit header
// holding a byte outside printable ASCII is not read (D9).
func usageRecord(raw []byte) string {
	lines := strings.Split(strings.ReplaceAll(string(raw), "\x00", ""), "\n")
	var u5, u7, r5, r7, claim string
	// Only lines a newline ends: read's last, unterminated line is not read.
	for _, l := range lines[:len(lines)-1] {
		l = strings.TrimSuffix(l, "\r")
		if !usageHeader.MatchString(l) || !cacheText([]byte(l)) {
			continue
		}
		name, value := l, l
		if at := strings.IndexByte(l, ':'); at >= 0 {
			name, value = l[:at], l[at+1:]
		}
		value = strings.TrimPrefix(value, " ")
		switch strings.ToLower(name) {
		case "anthropic-ratelimit-unified-5h-utilization":
			u5 = value
		case "anthropic-ratelimit-unified-7d-utilization":
			u7 = value
		case "anthropic-ratelimit-unified-5h-reset":
			r5 = value
		case "anthropic-ratelimit-unified-7d-reset":
			r7 = value
		case "anthropic-ratelimit-unified-representative-claim":
			claim = value
		}
	}
	if strings.ContainsAny(claim, "\t\n") {
		claim = ""
	}
	if u5 == "" && u7 == "" {
		return ""
	}
	return strings.Join([]string{u5, r5, u7, r7, claim}, "\t")
}

// printableASCII reports whether s is only printable ASCII, which every locale reads alike.
func printableASCII(s string) bool {
	for i := range len(s) {
		if s[i] < ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}

// cacheText reports whether b is printable ASCII, tabs and newlines.
func cacheText(b []byte) bool {
	for _, c := range b {
		if (c < ' ' || c > '~') && c != '\t' && c != '\n' {
			return false
		}
	}
	return true
}

// readRows is _usage_report_row for every name, and the shadow warnings.
func (r *usageReport) readRows() {
	ok := 0
	for _, n := range r.names {
		row := r.row(n)
		if len(n.shadows) > 0 {
			if n.valid {
				row.warn = append(row.warn, "shadows a later file of this name, which ccy never uses: remove the one you do not want")
			} else {
				row.warn = append(row.warn, "SHADOWED RENEWAL: ccy launches with this unusable file, not the later one; remove "+n.file)
			}
		}
		if row.status == "ok" {
			ok++
		}
		r.rows = append(r.rows, row)
	}
	if r.err == "" && ok == 0 {
		r.err = "usage could not be read for any token"
	}
}

func (r *usageReport) row(n usageName) usageRow {
	row := usageRow{status: "unavailable"}
	if !n.valid {
		switch n.expires {
		case "":
			row.reason, row.code = "the file name has no date (NAME.YYYY-MM-DD.token), so ccy will not launch with it", "no-date"
		case r.today:
			row.reason, row.code = "token expires today, so ccy will not launch with it; renew: ccy --update-token="+n.name, "expires-today"
		default:
			row.reason, row.code = "token expired on "+n.expires+"; renew: ccy --update-token="+n.name, "expired"
		}
		return row
	}
	lines, info, why := r.entry(n.name)
	if why != "" || line(lines, 0) != n.file {
		row.reason, row.code = "no figures were fetched for this token file", "not-fetched"
		return row
	}
	mtime := r.f.clock().ModTime(info).Unix()
	row.fetched = strconv.FormatInt(mtime, 10)
	code, record := line(lines, 1), line(lines, 2)
	now := r.now.Unix()
	stale := mtime < now && now-mtime >= r.s.ttl
	// The status of an answer gone stale says nothing of the token now; the failover tool moves a
	// session off a token reported as 401, so only a fresh answer reports one.
	if !stale && usageStatus.MatchString(code) {
		row.http = code
	}
	// A declaration explains a window the API left out of an answer. A refusal, or a figure gone
	// stale, is no answer, so the token's declaration is not applied to it: a header missing from
	// an error reply says nothing of the account, here or in the failover that reads this report.
	row.no5h = r.no5h[n.name] && !stale && usageSuccess.MatchString(code) && record != ""
	if !stale {
		row.extra = readExtras(line(lines, 4))
		row.retryAt = refusal(code, row.extra, mtime, now)
	}
	switch {
	case stale:
		row.reason, row.code = "this run's fetch did not complete, and the cached figures are out of date", "stale"
	case record == "":
		row.reason, row.code = usageFailureReason(code, line(lines, 3)), usageStatusCode(code)
	default:
		r.figures(&row, record)
	}
	if row.retryAt != "" && row.status != "ok" {
		row.reason = r.refusedText(row.retryAt)
	}
	return row
}

// figures reads one record into the row: the percentages, the warnings, the resets.
func (r *usageReport) figures(row *usageRow, record string) {
	f := strings.SplitN(record, "\t", 5)
	for len(f) < 5 {
		f = append(f, "")
	}
	u5, r5, u7, r7 := f[0], f[1], f[2], f[3]
	row.claim = strings.ReplaceAll(f[4], "\t", "")
	for _, b := range []struct {
		raw, label string
		pct        *string
	}{{u5, "5-hour", &row.p5}, {u7, "7-day", &row.p7}} {
		// A declared token has no 5-hour window, so its absence is expected; any other absence,
		// and any figure the API did send, is read as always.
		if b.raw == "" && b.label == "5-hour" && row.no5h {
			row.none5h = true
			continue
		}
		pct, warn := r.pct(b.raw)
		*b.pct = pct
		if warn != "" {
			row.warn = append(row.warn, b.label+": "+warn)
		}
	}
	if row.p5 != "" || row.p7 != "" {
		row.status = "ok"
	} else {
		row.reason, row.code = "the API sent no usable figures", "no-figures"
	}
	if usageEpoch.MatchString(r5) {
		row.r5 = r5
	}
	if usageEpoch.MatchString(r7) {
		row.r7 = r7
	}
}

// pct is _usage_report_pct: the percentage as the report prints it, or the warning.
func (r *usageReport) pct(raw string) (string, string) {
	if raw == "" {
		return "", "the API did not report it"
	}
	x, err := strconv.ParseFloat(raw, 64)
	if !usageNumber.MatchString(raw) || err != nil && !errors.Is(err, strconv.ErrRange) {
		return "", "the API sent a value that is not a number (" + raw + ")"
	}
	limit := float64(percentLimit)
	if r.s.scale == usageScaleFrac {
		limit = fractionLimit
	}
	if x > limit {
		return "", "SCALE MISMATCH, the API sent " + raw + ", impossible under CCY_USAGE_SCALE=" + r.s.scale
	}
	if r.s.scale == usageScaleFrac {
		x *= percentOfOne
	}
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", x), "0"), "."), ""
}

// usageFailureReason is why an entry has no figures: what the failed read recorded, else its
// status's reason.
func usageFailureReason(code, cause string) string {
	if code == usageNoResponse && cause != "" {
		return "could not read the API: " + cause
	}
	return usageStatusReason(code)
}

// usageStatusReason is _usage_status_reason.
func usageStatusReason(code string) string {
	switch code {
	case usageNoResponse:
		return "could not reach the API"
	case "401", "403":
		return "this token was not authorised to read it"
	case "429":
		return "rate limited"
	case "200":
		return "the API reported no limits"
	}
	return "HTTP " + code
}

// usageStatusCode is usageStatusReason as a word a consumer can switch on: the closed set
// documented as reason_code.
func usageStatusCode(code string) string {
	switch code {
	case usageNoResponse:
		return "no-response"
	case "401", "403":
		return "unauthorised"
	case "429":
		return "rate-limited"
	case "200":
		return "no-limits"
	}
	return "http-error"
}

// print writes the report and is its exit code: 0 when any token's usage was read.
func (r *usageReport) print() term.ExitCode {
	var p term.Printer
	if r.json {
		p.Print(r.f.Stdout, r.jsonText())
	} else {
		p.Print(r.f.Stdout, r.bars())
		if r.err != "" {
			p.Print(r.f.Stderr, usagePrefix+r.err+"\n")
		}
	}
	if err := p.Err(); err != nil {
		return r.f.fail(usagePrefix + "could not write the report: " + err.Error())
	}
	for _, row := range r.rows {
		if row.status == "ok" {
			return term.ExitOK
		}
	}
	return term.ExitFailure
}

func (r *usageReport) jsonText() string {
	var b strings.Builder
	b.WriteString("{\n  \"schema\": 1,\n  \"generated_at\": " + usageJSONTime(strconv.FormatInt(r.now.Unix(), 10)) +
		",\n  \"scale\": " + usageJSONString(r.s.scale) + ",\n  \"error\": " + usageJSONOrNull(cmp.Or(r.errForwarded, r.scrub(r.err))) + ",\n  \"tokens\": [")
	for i, n := range r.names {
		row := r.rows[i]
		if i > 0 {
			b.WriteString(",")
		}
		num := func(s string) string {
			if s == "" {
				return jsonNull
			}
			return s
		}
		fmt.Fprintf(&b, "\n    {\"name\": %s, \"file\": %s, \"expires\": %s, \"status\": %s, \"reason\": %s, \"five_hour_pct\": %s, \"seven_day_pct\": %s, \"resets\": {\"five_hour\": %s, \"seven_day\": %s}, \"binding_limit\": %s, \"http_status\": %s, \"fetched_at\": %s, \"warnings\": [%s], \"shadowed\": [%s], \"reason_code\": %s%s}",
			usageJSONString(n.name), usageJSONString(n.file), usageJSONOrNull(n.expires), usageJSONString(row.status),
			usageJSONOrNull(row.reason), num(row.p5), num(row.p7), usageJSONTime(row.r5), usageJSONTime(row.r7),
			usageJSONOrNull(row.claim), num(row.http), usageJSONTime(row.fetched), usageJSONList(row.warn), usageJSONList(n.shadows), usageJSONOrNull(row.code), no5hKey(row)+extraKeys(row.extra)+retryKey(row))
	}
	if len(r.names) > 0 {
		b.WriteString("\n  ]\n}\n")
	} else {
		b.WriteString("]\n}\n")
	}
	return b.String()
}

// scrub is the error with the token and cache directories named by role: the JSON is forwarded,
// and those paths hold the install's home.
func (r *usageReport) scrub(text string) string {
	for _, d := range []struct{ path, role string }{{r.cacheDir, "the usage cache"}, {r.dir, "the token directory"}} {
		if d.path != "" {
			text = strings.ReplaceAll(text, d.path, d.role)
		}
	}
	return text
}

func usageJSONList(items []string) string {
	quoted := make([]string, 0, len(items))
	for _, s := range items {
		quoted = append(quoted, usageJSONString(s))
	}
	return strings.Join(quoted, ", ")
}

// usageJSONString is _usage_json_str: \ " newline, return and tab escaped, then every other
// control byte as \u00XX.
func usageJSONString(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := range len(s) {
		switch c := s[i]; c {
		case '\\':
			b.WriteString(`\\`)
		case '"':
			b.WriteString(`\"`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if c < ' ' || c == 0x7f {
				fmt.Fprintf(&b, `\u%04x`, c)
			} else {
				b.WriteByte(c)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func usageJSONOrNull(s string) string {
	if s == "" {
		return jsonNull
	}
	return usageJSONString(s)
}

// usageJSONTime is an epoch as an ISO-8601 UTC string, null when it is not one.
func usageJSONTime(epoch string) string {
	e, err := strconv.ParseInt(epoch, 10, 64)
	if !usageEpoch.MatchString(epoch) || err != nil {
		return jsonNull
	}
	return usageJSONString(time.Unix(e, 0).UTC().Format("2006-01-02T15:04:05Z"))
}

// The token menu's bar (lib/token-management.bash _usage_bar): its width, and the colours of
// its filled part by how much is used and of its track.
const (
	usageBarWidth = 20
	barOrangeFrom = 50
	barRedFrom    = 85
	barGreen      = "\x1b[32m"
	barOrange     = "\x1b[38;5;208m"
	barRed        = "\x1b[31m"
	barTrack      = "\x1b[90m"
	usageDim      = "\x1b[2m"
	usageIndent   = "       "
)

// bars draws each name as the token menu does: a heading with the expiry, a bar per limit with
// its figure and reset, the binding limit, then why there are no figures, the warnings and the
// shadowed files; a blank line between names.
func (r *usageReport) bars() string {
	colour := r.f.colourOnFor(r.f.Stdout)
	paint := func(code, text string) string {
		if colour {
			return code + text + colourReset
		}
		return text
	}
	width := 0
	for _, n := range r.names {
		width = max(width, len(n.name))
	}
	var b strings.Builder
	for i, n := range r.names {
		row := r.rows[i]
		if i > 0 {
			b.WriteString("\n")
		}
		expires := "expires " + n.expires
		if n.expires == "" {
			expires = "no expiry date in its file name"
		}
		fmt.Fprintf(&b, "%-*s   %s\n", width, n.name, expires)
		if row.status != "ok" {
			b.WriteString(usageIndent + paint(usageDim, "usage unavailable — "+row.reason) + "\n")
		}
		if row.none5h && row.status == "ok" {
			b.WriteString(usageIndent + paint(usageDim, "5-hour limit   none declared") + "\n")
		}
		r.barLine(&b, colour, "5-hour limit", row.p5, row.r5, "")
		r.barLine(&b, colour, "weekly limit", row.p7, row.r7, weeklyMark(row, paint))
		r.extraLines(&b, row, paint)
		if row.claim != "" {
			b.WriteString(usageIndent + paint(usageDim, "binding limit: "+usageClaimLabel(row.claim)) + "\n")
		}
		for _, w := range row.warn {
			b.WriteString(usageIndent + paint(colourYellow, "warning: "+w) + "\n")
		}
		for _, sh := range n.shadows {
			b.WriteString(usageIndent + "shadowed: " + sh + " is never used; ccy --token " + n.name + " launches with " + n.file + "\n")
		}
	}
	return b.String()
}

// weeklyMark is the note after the weekly bar once its warning mark is past, else nothing.
func weeklyMark(row usageRow, paint func(code, text string) string) string {
	if !row.extra.pastMark {
		return ""
	}
	return "   " + paint(colourYellow, "▲ past the warning mark")
}

// extraLines are the lines under the bars for the facts beyond the figures: the overage state,
// and a refusal that carried figures (one that did not is the reason line above).
func (r *usageReport) extraLines(b *strings.Builder, row usageRow, paint func(code, text string) string) {
	if row.extra.overage != "" {
		fmt.Fprintf(b, "%s%-14s %s\n", usageIndent, "overage", row.extra.overageText())
	}
	if row.retryAt != "" && row.status == "ok" {
		b.WriteString(usageIndent + paint(colourYellow, r.refusedText(row.retryAt)) + "\n")
	}
}

// barLine is one limit's line, none for a limit with no figure (its warning says why).
func (r *usageReport) barLine(b *strings.Builder, colour bool, label, pct, reset, note string) {
	if pct == "" {
		return
	}
	when := r.resetText(reset)
	switch {
	case when == "-":
		when = ""
	case strings.HasPrefix(when, "in "):
		when = "   resets " + when
	default:
		when = "   " + when
	}
	fmt.Fprintf(b, "%s%-14s %s %s%s%s\n", usageIndent, label, usageBar(pct, colour), usagePctLabel(pct), when, note)
}

// usageBar is _usage_bar: the share used, rounded, of usageBarWidth cells, over a track.
func usageBar(pct string, colour bool) string {
	x, err := strconv.ParseFloat(pct, 64)
	if err != nil {
		x = 0
	}
	p, err := strconv.Atoi(strconv.FormatFloat(x, 'f', 0, 64))
	if err != nil {
		p = 0
	}
	p = min(max(p, 0), percentOfOne)
	filled := (p*usageBarWidth + percentOfOne/2) / percentOfOne
	full, empty := strings.Repeat("█", filled), strings.Repeat("░", usageBarWidth-filled)
	if !colour {
		return full + empty
	}
	code := barGreen
	switch {
	case p >= barRedFrom:
		code = barRed
	case p >= barOrangeFrom:
		code = barOrange
	}
	return code + full + barTrack + empty + colourReset
}

// resetText is _usage_report_reset_text: "in 4 hours (2026-10-10 18:00 UTC)", or "-".
func (r *usageReport) resetText(reset string) string {
	e, err := strconv.ParseInt(reset, 10, 64)
	if !usageEpoch.MatchString(reset) || err != nil {
		return "-"
	}
	return usageHumanReset(e, r.now.Unix()) + " (" + time.Unix(e, 0).In(r.now.Location()).Format("2006-01-02 15:04 MST") + ")"
}

// usageHumanReset is _usage_human_reset less its "resets " (which the report drops): the time
// to a reset in words, to the nearest unit.
func usageHumanReset(epoch, now int64) string {
	delta := epoch - now
	if delta <= 0 {
		return "resetting now"
	}
	var n int64
	var unit string
	switch {
	case delta < minutesBelow:
		n, unit = (delta+secondsPerMin/2)/secondsPerMin, "minute"
	case delta < hoursBelow:
		n, unit = (delta+secondsPerHr/2)/secondsPerHr, "hour"
	default:
		n, unit = (delta+secondsPerDay/2)/secondsPerDay, "day"
	}
	if n != 1 {
		unit += "s"
	}
	return fmt.Sprintf("in %d %s", n, unit)
}

// usagePctLabel is _usage_pct_label: the percentage in four columns, "<1%" for a value above
// nought that rounds to it.
func usagePctLabel(v string) string {
	x, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return v
	}
	p := strconv.FormatFloat(x, 'f', 0, 64)
	if p == "0" && nonZeroDigit.MatchString(v) {
		return fmt.Sprintf("%4s", "<1%")
	}
	return fmt.Sprintf("%3s%%", p)
}

// usageClaimLabel is _usage_claim_label.
func usageClaimLabel(claim string) string {
	switch claim {
	case "five_hour":
		return "5-hour limit"
	case "seven_day":
		return "weekly limit"
	case "seven_day_opus":
		return "weekly limit (Opus)"
	case "seven_day_sonnet":
		return "weekly limit (Sonnet)"
	}
	return claim
}

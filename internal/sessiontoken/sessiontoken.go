// Package sessiontoken answers which token a session runs on, by name only.
package sessiontoken

import (
	"errors"
	"io"
	"regexp"
	"strings"
)

// EnvName is the variable the launcher passes into the container: the selected token's name, never
// its file path or its value.
const EnvName = "CCY_SESSION_TOKEN_NAME"

// ErrNoSource is the one reason a name cannot be given. It is closed: it never carries the value
// it refused, because a refused value may be a credential.
var ErrNoSource = errors.New("no-source")

// plainName is the charset the launcher already enforces for a token name; a path, a file name or
// a credential does not fit it, so a wrong value is refused and never echoed.
var plainName = regexp.MustCompile(`\A[A-Za-z0-9_-]{1,48}\z`)

// credentialPrefixes begin the credentials this tooling handles; a value that does is refused even
// though it fits the charset.
var credentialPrefixes = []string{"sk-", "ghp_", "gho_", "ghu_", "ghs_", "ghr_", "github_pat_", "glpat-"}

const (
	exitNoSource = 1
	exitUsage    = 64
)

// Name is the token name in the environment, or ErrNoSource.
func Name(environ func(string) string) (string, error) {
	v := environ(EnvName)
	if !plainName.MatchString(v) || looksLikeCredential(v) {
		return "", ErrNoSource
	}

	return v, nil
}

// Run is the command: the name and a newline on stdout and 0, or nothing on stdout, the closed
// reason on stderr and a non-zero status. A write that fails is a failure too.
func Run(args []string, environ func(string) string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		return refuse(stderr, "ccy-session-token-name: takes no arguments", exitUsage)
	}

	name, err := Name(environ)
	if err != nil {
		return refuse(stderr, err.Error(), exitNoSource)
	}

	if _, err := io.WriteString(stdout, name+"\n"); err != nil {
		return exitNoSource
	}

	return 0
}

func refuse(stderr io.Writer, message string, code int) int {
	if _, err := io.WriteString(stderr, message+"\n"); err != nil {
		return exitNoSource
	}

	return code
}

func looksLikeCredential(v string) bool {
	lower := strings.ToLower(v)

	for _, p := range credentialPrefixes {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}

	return false
}

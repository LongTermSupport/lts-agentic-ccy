package ccystart

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/gitenv"
	"github.com/LongTermSupport/lts-agentic-ccy/internal/rootfs"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
	"github.com/LongTermSupport/lts-agentic-go-kit/fsx"
)

const (
	gitConfigName   = ".gitconfig"
	signersSubdir   = ".config/ccy"
	signersName     = "allowed_signers"
	signersOption   = "gpg.ssh.allowedSignersFile"
	signingKeyName  = "user.signingkey"
	inlineKeyPrefix = "key::"
	signersMode     = 0o600
	signersDirMode  = 0o750
	// gitUnset is the exit status of `git config --get` for a key that is not set.
	gitUnset = 1
)

// allowedSigners lets git in the container verify the commits the session signs (issue 109). The
// launcher names the signing key in ~/.gitconfig's user.signingkey, as the public half the agent
// offers (key::<type> <blob>) or as the key file mounted in the container; git can only report a
// signature as good when gpg.ssh.allowedSignersFile names a file holding that public key. A
// session with no signing key has nothing to verify and is left alone. A key the container cannot
// turn into a public key is said so, and the session starts, because it still signs.
func (s *start) allowedSigners(ctx context.Context) error {
	home := s.get("HOME")
	if home == "" {
		return nil
	}

	config := filepath.Join(home, gitConfigName)

	key, found, err := s.gitValue(ctx, config, signingKeyName)
	if err != nil || !found {
		return err
	}

	public, err := s.publicKey(ctx, key)
	if err != nil {
		s.sayf("Commit signatures: cannot verify commit signatures here (%v); git log --show-signature reports none.\n", err)

		return nil
	}

	file := filepath.Join(home, signersSubdir, signersName)
	if err := os.MkdirAll(filepath.Dir(file), signersDirMode); err != nil {
		s.sayf("✗ CCY: could not make %s: %v\n", filepath.Dir(file), err)

		return errRefused
	}

	if err := fsx.WriteAtomic(file, "the allowed signers file", []byte("* "+public+"\n"), signersMode); err != nil {
		s.sayf("✗ CCY: %v\n", err)

		return errRefused
	}

	if _, err := s.Runner.Run(ctx, execx.Cmd{Name: "git", Args: []string{"config", "--file", config, signersOption, file}, Unset: gitenv.Vars()}); err != nil {
		s.sayf("✗ CCY: could not set %s in %s: %v\n", signersOption, config, err)

		return errRefused
	}

	return nil
}

// gitValue reads one git setting from the file; found is false when it is not set.
func (s *start) gitValue(ctx context.Context, config, name string) (string, bool, error) {
	res, err := s.Runner.Run(ctx, execx.Cmd{Name: "git", Args: []string{"config", "--file", config, "--get", name}, Unset: gitenv.Vars()})
	if exit, ok := errors.AsType[*execx.ExitError](err); ok && exit.Code == gitUnset {
		return "", false, nil
	}

	if err != nil {
		s.sayf("✗ CCY: could not read %s from %s: %v\n", name, config, err)

		return "", false, errRefused
	}

	return strings.TrimSpace(string(res.Stdout)), true, nil
}

// publicKey is "<type> <blob>" of the signing key: the inline public half, or the public half
// ssh-keygen derives from the key file. A key file that needs a passphrase gets no prompt: its
// public half is the one the agent offers, since that is what signs with it. A locked key file in
// the PEM format gives no fingerprint to find it by, and is said so; neither call may ask.
func (s *start) publicKey(ctx context.Context, key string) (string, error) {
	if inline, ok := strings.CutPrefix(key, inlineKeyPrefix); ok {
		return typeAndBlob(inline)
	}

	if _, err := rootfs.Stat(key); err != nil {
		return "", fmt.Errorf("the signing key %s is not in this container: %w", key, err)
	}

	res, err := s.Runner.Run(ctx, execx.Cmd{Name: "ssh-keygen", Args: []string{"-y", "-P", "", "-f", key}})
	if err == nil {
		return typeAndBlob(string(bytes.TrimSpace(res.Stdout)))
	}

	public, agentErr := s.agentKey(ctx, key)
	if agentErr != nil {
		return "", fmt.Errorf("the public half of %s cannot be read: %w", key, errors.Join(err, agentErr))
	}

	return public, nil
}

// agentKey is the key the agent offers under the fingerprint of the key file, which ssh-keygen
// reads without the passphrase.
func (s *start) agentKey(ctx context.Context, key string) (string, error) {
	res, err := s.Runner.Run(ctx, execx.Cmd{Name: "ssh-keygen", Args: []string{"-l", "-P", "", "-E", "sha256", "-f", key}})
	if err != nil {
		return "", fmt.Errorf("its fingerprint cannot be read: %w", err)
	}

	fields := strings.Fields(string(res.Stdout))
	if len(fields) < 2 {
		return "", errors.New("ssh-keygen printed no fingerprint")
	}
	want := fields[1]

	res, err = s.Runner.Run(ctx, execx.Cmd{Name: "ssh-add", Args: []string{"-L"}})
	if err != nil {
		return "", fmt.Errorf("the ssh-agent offers no key: %w", err)
	}

	for line := range strings.Lines(string(res.Stdout)) {
		public, err := typeAndBlob(line)
		if err != nil {
			// The line is not repeated: what an agent lists carries comments of its owner's.
			return "", errors.New("the ssh-agent listed a line that is not a public key")
		}

		blob, err := base64.StdEncoding.DecodeString(strings.Fields(public)[1])
		if err != nil {
			return "", fmt.Errorf("a key the ssh-agent offers is not base64: %w", err)
		}

		sum := sha256.Sum256(blob)
		if "SHA256:"+base64.RawStdEncoding.EncodeToString(sum[:]) == want {
			return public, nil
		}
	}

	return "", errors.New("the ssh-agent does not offer this key")
}

// typeAndBlob is the first two fields of a public key line, the comment left out.
func typeAndBlob(line string) (string, error) {
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return "", fmt.Errorf("%q is not a public key", line)
	}

	return fields[0] + " " + fields[1], nil
}

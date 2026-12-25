// Package releasetag verifies a release tag's own signature before the release workflow signs
// anything (issue 282).
package releasetag

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/LongTermSupport/lts-agentic-ccy/internal/gitenv"
	"github.com/LongTermSupport/lts-agentic-go-kit/execx"
)

const (
	sshSignature = "-----BEGIN SSH SIGNATURE-----"
	signersName  = "release-tag-signers"
)

// Verify fails unless origin's tag is an annotated tag of commit, named tag inside the signed
// object, with an SSH signature by a key in release-tag-signers as origin's branch holds it now,
// so a key removed there is trusted on no older commit. The tag is fetched from origin first: a
// CI checkout can leave the local ref pointing at the commit, without the tag object.
func Verify(ctx context.Context, run execx.Runner, checkout, tag, commit, branch string) (err error) {
	git := func(args ...string) (execx.Result, error) {
		return run.Run(ctx, execx.Cmd{Name: "git", Args: args, Dir: checkout, Unset: gitenv.Vars()})
	}
	ref := "refs/tags/" + tag
	if _, err := git("fetch", "--force", "--no-tags", "origin", ref+":"+ref); err != nil {
		return fmt.Errorf("fetch the tag %s: %w", tag, err)
	}
	res, err := git("cat-file", "tag", ref)
	if err != nil {
		return fmt.Errorf("%s is not an annotated tag, so nothing signs it: %w", tag, err)
	}
	// A tag object opens with its object, type and tag headers, in that order.
	lines := strings.Split(string(res.Stdout), "\n")
	if len(lines) < 3 || lines[0] != "object "+commit || lines[1] != "type commit" {
		return fmt.Errorf("the tag %s is not of the released commit %s", tag, commit)
	}
	if lines[2] != "tag "+tag {
		return fmt.Errorf("the tag object at %s names itself %q: a signature holds for its own name only", tag, strings.TrimPrefix(lines[2], "tag "))
	}
	if !strings.Contains(string(res.Stdout), sshSignature) {
		return fmt.Errorf("the tag %s carries no SSH signature", tag)
	}
	if _, err := git("fetch", "--force", "--no-tags", "origin", "refs/heads/"+branch); err != nil {
		return fmt.Errorf("fetch the branch %s: %w", branch, err)
	}
	signers, err := git("cat-file", "blob", "FETCH_HEAD:"+signersName)
	if err != nil {
		return fmt.Errorf("read %s from %s: %w", signersName, branch, err)
	}
	dir, err := os.MkdirTemp("", signersName)
	if err != nil {
		return err
	}
	defer func() {
		err = errors.Join(err, os.RemoveAll(dir))
	}()
	file := filepath.Join(dir, signersName)
	if err := os.WriteFile(file, signers.Stdout, 0o600); err != nil {
		return err
	}
	if _, err := git("-c", "gpg.ssh.allowedSignersFile="+file, "verify-tag", ref); err != nil {
		return fmt.Errorf("the signature of the tag %s does not verify against %s of %s: %w", tag, signersName, branch, err)
	}
	return nil
}

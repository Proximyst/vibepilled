package patchstack

import (
	"cmp"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

const (
	patchTipRef   = "refs/vibectl/patch-tip"
	patchStackRef = "refs/vibectl/patch-stack"
	zeroOID       = "0000000000000000000000000000000000000000"
)

// Tracking records the refs that tie a source checkout to the applied patch stack.
// A missing ref is represented by an empty field.
type Tracking struct {
	Tip            string
	FingerprintOID string
}

// ReadTracking reads the current patch tip and fingerprint blob OIDs.
func ReadTracking(ctx context.Context, dir string) (Tracking, error) {
	out, err := trackingGit(ctx, dir, "", "read patch tracking refs",
		"for-each-ref", "--format=%(refname) %(objectname)", patchTipRef, patchStackRef)
	if err != nil {
		return Tracking{}, err
	}
	var t Tracking
	for line := range strings.SplitSeq(strings.TrimSpace(out), "\n") {
		ref, oid, _ := strings.Cut(line, " ")
		switch ref {
		case patchTipRef:
			t.Tip = oid
		case patchStackRef:
			t.FingerprintOID = oid
		}
	}
	return t, nil
}

// Matches reports whether the recorded fingerprint blob contains fingerprint.
func (t Tracking) Matches(ctx context.Context, dir, fingerprint string) (bool, error) {
	if t.FingerprintOID == "" {
		return false, nil
	}
	out, err := trackingGit(ctx, dir, "", "read patch stack fingerprint", "cat-file", "blob", t.FingerprintOID)
	if err != nil {
		return false, err
	}
	return out == fingerprint, nil
}

// Advance records tip (HEAD or a validated commit OID) and fingerprint together,
// provided neither ref has changed since t was read.
func (t Tracking) Advance(ctx context.Context, dir, tip, fingerprint string) error {
	if tip == "HEAD" {
		out, err := trackingGit(ctx, dir, "", "resolve patch tip", "rev-parse", "--verify", "HEAD^{commit}")
		if err != nil {
			return err
		}
		tip = strings.TrimSpace(out)
	}
	oid, err := trackingGit(ctx, dir, fingerprint, "write patch stack fingerprint", "hash-object", "-w", "--stdin")
	if err != nil {
		return err
	}

	updates := fmt.Sprintf("option no-deref\nupdate %s %s %s\noption no-deref\nupdate %s %s %s\n",
		patchTipRef, tip, cmp.Or(t.Tip, zeroOID),
		patchStackRef, strings.TrimSpace(oid), cmp.Or(t.FingerprintOID, zeroOID))
	_, err = trackingGit(ctx, dir, updates, "update patch tracking refs", "update-ref", "--stdin")
	return err
}

func trackingGit(ctx context.Context, dir, input, action string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	if input != "" {
		cmd.Stdin = strings.NewReader(input)
	}
	out, err := cmd.Output()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			if stderr := strings.TrimSpace(string(exit.Stderr)); stderr != "" {
				return "", fmt.Errorf("%s: %w: %s", action, err, stderr)
			}
		}
		return "", fmt.Errorf("%s: %w", action, err)
	}
	return string(out), nil
}

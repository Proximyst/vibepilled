package extract

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"

	"vibepilled/vibectl/internal/patchstack"
	"vibepilled/vibectl/internal/project"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:      "extract",
		Usage:     "Append committed source changes to the patch stack",
		ArgsUsage: "<software>",
		Description: `Export commits after the checkout's patch-tip marker through HEAD, ignoring
uncommitted changes. The upstream pin and patch stack must still match.
A legacy checkout without a recorded stack fingerprint requires --since.
If a patch-tip marker exists, --since must resolve to that same commit.

Use 'git log' in the source checkout to identify the exact boundary:
  vibectl extract --since <last-already-patched-commit> <software>`,
		Flags: []cli.Flag{
			&cli.StringFlag{Name: "since", Usage: "Last commit already represented by the patch stack"},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return project.Action(func(ctx context.Context, p project.Project) error {
				return extract(ctx, p, cmd.String("since"), cmd.IsSet("since"))
			})(ctx, cmd)
		},
	}
}

func extract(ctx context.Context, p project.Project, since string, hasSince bool) error {
	checkout, err := filepath.EvalSymlinks(p.Checkout())
	if err != nil {
		return err
	}
	git := func(args ...string) *exec.Cmd {
		cmd := exec.CommandContext(ctx, "git", append([]string{"--no-replace-objects"}, args...)...)
		cmd.Dir = checkout
		return cmd
	}
	root, err := output(git("rev-parse", "--show-toplevel"))
	if err != nil {
		return err
	}
	if root != checkout {
		return fmt.Errorf("%s is not the root of a Git checkout", p.Checkout())
	}

	head, err := output(git("rev-parse", "--verify", "HEAD^{commit}"))
	if err != nil {
		return err
	}
	tracking, err := patchstack.ReadTracking(ctx, checkout)
	if err != nil {
		return err
	}
	tip := tracking.Tip
	base := tip
	if hasSince {
		if since == "" {
			return errors.New("--since requires a revision")
		}
		base, err = output(git("rev-parse", "--verify", "--end-of-options", since+"^{commit}"))
		if err != nil {
			return err
		}
		if tip != "" && base != tip {
			return fmt.Errorf("--since resolves to %s, but the patch-tip marker is %s", base, tip)
		}
	} else if tip == "" || tracking.FingerprintOID == "" {
		return errors.New("checkout has no complete patch-stack record; use git log in the source checkout and pass --since <last-already-patched-commit>")
	}
	commit, err := output(git("rev-parse", "--verify", base+"^{commit}"))
	if err != nil {
		return err
	}
	if commit != base {
		return fmt.Errorf("patch-tip marker %s does not point directly to a commit", base)
	}

	pin := p.Metadata.Commit
	if len(pin) != 40 || strings.Trim(pin, "0123456789abcdef") != "" {
		return fmt.Errorf("%s: commit must be a full Git SHA-1", p.Manifest())
	}
	if err := requireAncestor(git("merge-base", "--is-ancestor", pin, base), "metadata pin", "extraction base"); err != nil {
		return err
	}
	if err := requireAncestor(git("merge-base", "--is-ancestor", base, head), "extraction base", "HEAD"); err != nil {
		return err
	}
	if base == head {
		slog.InfoContext(ctx, "No new commits to extract", "path", checkout)
		return nil
	}

	// Compare each commit's tree with its sole parent's tree before generating
	// patches: format-patch can omit commits that a patch stack cannot represent.
	parentTree, err := output(git("rev-parse", "--verify", base+"^{tree}"))
	if err != nil {
		return err
	}
	log, err := output(git("log", "--reverse", "--no-show-signature", "--no-color", "--no-decorate",
		"--format=%H %P %T", base+".."+head, "--"))
	if err != nil {
		return err
	}
	parent := base
	count := 0
	for line := range strings.SplitSeq(log, "\n") {
		fields := strings.Fields(line)
		if len(fields) != 3 || fields[1] != parent {
			return fmt.Errorf("commits from %s to %s must form a linear history without merges", base, head)
		}
		id, tree := fields[0], fields[2]
		if tree == parentTree {
			return fmt.Errorf("cannot extract empty commit %s", id)
		}
		count++
		parent, parentTree = id, tree
	}
	if parent != head {
		return fmt.Errorf("commit history from %s did not reach %s", base, head)
	}

	patchDir := filepath.Join(p.Path, "patches")
	if err := os.MkdirAll(patchDir, 0755); err != nil {
		return err
	}
	last, err := lastPatchNumber(patchDir)
	if err != nil {
		return err
	}
	if count > patchstack.MaxNumber-last {
		return fmt.Errorf("%s: not enough numbered patch slots for %d commits", patchDir, count)
	}
	staging, err := os.MkdirTemp(patchDir, ".extract-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)

	if _, err := output(git("format-patch", "--quiet", "--output-directory", staging,
		fmt.Sprintf("--start-number=%d", last+1), "--suffix=.patch", "--no-numbered-files",
		"--subject-prefix=PATCH", "--binary", "--full-index", "--no-numbered", "--no-cover-letter",
		"--no-thread", "--no-signature", "--no-notes", "--no-base", "--no-color",
		"--no-ext-diff", "--no-textconv", "--no-relative", "--ignore-submodules=none",
		"--submodule=short", "--src-prefix=a/", "--dst-prefix=b/", base+".."+head, "--")); err != nil {
		return err
	}
	files, err := os.ReadDir(staging)
	if err != nil {
		return err
	}
	if len(files) != count {
		return fmt.Errorf("git format-patch produced %d files for %d commits", len(files), count)
	}
	names := make([]string, len(files))
	for i, file := range files {
		name := file.Name()
		if !file.Type().IsRegular() || filepath.Ext(name) != ".patch" || patchstack.Number(name) != last+i+1 {
			return fmt.Errorf("unexpected generated patch %s", name)
		}
		names[i] = name
	}

	fingerprint := patchstack.NewFingerprint(pin)
	if err := fingerprint.AddDirectory(patchDir); err != nil {
		return err
	}
	if tracking.FingerprintOID != "" {
		matches, err := tracking.Matches(ctx, checkout, fingerprint.Sum())
		if err != nil {
			return err
		}
		if !matches {
			return errors.New("upstream pin or patch stack changed since this checkout was prepared; reconcile local commits with the current stack before extracting")
		}
	}
	for _, name := range names {
		if err := fingerprint.Add(filepath.Join(staging, name)); err != nil {
			return err
		}
	}

	advance := func() error {
		return tracking.Advance(ctx, checkout, head, fingerprint.Sum())
	}
	if err := publish(staging, patchDir, names, advance); err != nil {
		return err
	}
	slog.InfoContext(ctx, "Extracted patches", "count", len(names), "path", patchDir)
	return nil
}

func lastPatchNumber(dir string) (int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, err
	}
	last := 0
	for _, entry := range entries {
		last = max(last, patchstack.Number(entry.Name()))
	}
	nextPrefix := fmt.Sprintf("%04d-", last+1)
	for i := len(entries) - 1; i >= 0; i-- {
		entry := entries[i]
		name := entry.Name()
		if name < nextPrefix {
			break
		}
		applicable, err := patchstack.IsApplicable(entry)
		if err != nil {
			return 0, err
		}
		if !applicable {
			continue
		}
		return 0, fmt.Errorf("%s: cannot append after unnumbered patch %s", dir, name)
	}
	return last, nil
}

func output(cmd *exec.Cmd) (string, error) {
	data, err := cmd.Output()
	if err != nil {
		return "", commandError(cmd, err)
	}
	return strings.TrimSuffix(string(data), "\n"), nil
}

func exitedWith(err error, status int) bool {
	var exit *exec.ExitError
	return errors.As(err, &exit) && exit.ExitCode() == status
}

func commandError(cmd *exec.Cmd, err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return fmt.Errorf("%s: %w: %s", cmd.String(), err, strings.TrimSpace(string(exit.Stderr)))
	}
	return fmt.Errorf("%s: %w", cmd.String(), err)
}

func requireAncestor(cmd *exec.Cmd, older, newer string) error {
	_, err := output(cmd)
	if exitedWith(err, 1) {
		return fmt.Errorf("%s is not an ancestor of %s", older, newer)
	}
	return err
}

func publish(staging, dir string, names []string, advance func() error) (err error) {
	published := 0
	defer func() {
		if err != nil {
			for _, name := range names[:published] {
				err = errors.Join(err, os.Remove(filepath.Join(dir, name)))
			}
		}
	}()
	for _, name := range names {
		if err := os.Link(filepath.Join(staging, name), filepath.Join(dir, name)); err != nil {
			return err
		}
		published++
	}
	return advance()
}

package apply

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
	"vibepilled/vibectl/internal/process"
	"vibepilled/vibectl/internal/project"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:        "apply",
		Usage:       "Apply a patch stack to the pinned upstream source",
		Description: "Clone the pinned upstream source and apply the project's patch stack. By default an existing checkout is kept. Use extract to save local commits as patches before reapplying.",
		ArgsUsage:   "<software>",
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:    "force",
				Aliases: []string{"f"},
				Usage:   "Replace the existing checkout, discarding local commits and all uncommitted and untracked work, only after the new patch stack succeeds",
			},
		},
		Action: func(ctx context.Context, cmd *cli.Command) error {
			return project.Action(func(ctx context.Context, p project.Project) error {
				return apply(ctx, p, cmd.Bool("force"))
			})(ctx, cmd)
		},
	}
}

func applyScript(ctx context.Context, checkout, patch string) error {
	if err := process.Run(ctx, checkout, patch); err != nil {
		return err
	}
	if err := process.Run(ctx, checkout, "git", "add", "--all"); err != nil {
		return err
	}
	err := process.Run(ctx, checkout, "git", "diff", "--cached", "--quiet")
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return process.Run(ctx, checkout, "git", "commit", "--no-gpg-sign", "-m", filepath.Base(patch))
	}
	return err
}

func apply(ctx context.Context, p project.Project, force bool) error {
	destination := p.Checkout()
	old, err := os.Lstat(destination)
	if err == nil {
		if !force {
			return fmt.Errorf("%s already exists; use vibectl extract to save local commits as patches, then reapply with --force, or move the checkout aside", destination)
		}
		if err := validateReplacement(ctx, destination, old); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	upstream := &p.Metadata
	if upstream.Repo == "" || upstream.Branch == "" {
		return fmt.Errorf("%s: repo and branch are required", p.Manifest())
	}
	if len(upstream.Commit) != 40 || strings.Trim(upstream.Commit, "0123456789abcdef") != "" {
		return fmt.Errorf("%s: commit must be a full Git SHA-1", p.Manifest())
	}

	patchDir := filepath.Join(p.Path, "patches")
	patches, err := os.ReadDir(patchDir)
	if err != nil {
		return err
	}

	// Stage next to the destination so publication stays on the same filesystem.
	staging, err := os.MkdirTemp(p.Path, ".src-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(staging)
	checkout := filepath.Join(staging, "src")
	if err := process.Run(ctx, staging, "git", "clone", "--no-checkout", "--single-branch", "--no-tags",
		"--branch="+upstream.Branch, "--", upstream.Repo, "src"); err != nil {
		return err
	}
	if err := process.Run(ctx, checkout, "git", "switch", "--detach", "--", upstream.Commit); err != nil {
		return err
	}

	fingerprint := patchstack.NewFingerprint(upstream.Commit)
	// os.ReadDir returns entries in filename order.
	for _, entry := range patches {
		if !entry.Type().IsRegular() {
			continue
		}
		applicable, err := patchstack.IsApplicable(entry)
		if err != nil {
			return err
		}
		if !applicable {
			slog.WarnContext(ctx, "Skipping non-executable patch", "patch", entry.Name())
			continue
		}
		patch := filepath.Join(patchDir, entry.Name())
		if err := fingerprint.Add(patch); err != nil {
			return err
		}
		if filepath.Ext(patch) == ".patch" {
			if err := process.Run(ctx, checkout, "git", "am", "--3way", "--no-gpg-sign", "--", patch); err != nil {
				return err
			}
			continue
		}
		if err := applyScript(ctx, checkout, patch); err != nil {
			return err
		}
	}

	if err := (patchstack.Tracking{}).Advance(ctx, checkout, "HEAD", fingerprint.Sum()); err != nil {
		return err
	}
	if err := publishCheckout(ctx, checkout, destination, old); err != nil {
		return err
	}
	slog.InfoContext(ctx, "Patched source", "path", destination)
	return nil
}

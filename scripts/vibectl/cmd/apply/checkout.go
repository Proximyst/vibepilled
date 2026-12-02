package apply

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func validateReplacement(ctx context.Context, path string, info os.FileInfo) error {
	if !info.IsDir() {
		return fmt.Errorf("refusing to replace %s: checkout must be a directory, not a symlink or other file", path)
	}
	gitDir := filepath.Join(path, ".git")
	gitInfo, err := os.Lstat(gitDir)
	if errors.Is(err, os.ErrNotExist) || (err == nil && !gitInfo.IsDir()) {
		return fmt.Errorf("refusing to replace %s: checkout must have its own .git directory (not a linked worktree)", path)
	}
	if err != nil {
		return err
	}
	if _, err := os.Lstat(filepath.Join(gitDir, "commondir")); err == nil {
		return fmt.Errorf("refusing to replace %s: checkout uses a separate Git common directory", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}

	env := slices.DeleteFunc(os.Environ(), func(v string) bool {
		return strings.HasPrefix(v, "GIT_COMMON_DIR=") || strings.HasPrefix(v, "GIT_WORK_TREE=")
	})
	git := func(args ...string) ([]byte, error) {
		cmd := exec.CommandContext(ctx, "git", append([]string{"--git-dir=" + gitDir}, args...)...)
		cmd.Dir = path
		cmd.Env = env
		return cmd.Output()
	}
	root, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return fmt.Errorf("refusing to replace %s: cannot identify Git checkout root: %w", path, err)
	}
	rootInfo, err := os.Stat(strings.TrimSuffix(string(root), "\n"))
	if err != nil || !os.SameFile(rootInfo, info) {
		return fmt.Errorf("refusing to replace %s: Git checkout root is elsewhere", path)
	}
	worktrees, err := git("worktree", "list", "--porcelain", "-z")
	if err != nil {
		return fmt.Errorf("refusing to replace %s: cannot list Git worktrees: %w", path, err)
	}
	trees := 0
	for field := range strings.SplitSeq(string(worktrees), "\x00") {
		if strings.HasPrefix(field, "worktree ") {
			trees++
		}
	}
	if trees != 1 {
		return fmt.Errorf("refusing to replace %s: expected one Git worktree, found %d", path, trees)
	}
	return nil
}

func publishCheckout(ctx context.Context, checkout, destination string, old os.FileInfo) error {
	current, err := os.Lstat(destination)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if old == nil && current == nil {
		return os.Rename(checkout, destination)
	}
	if old == nil || current == nil || !os.SameFile(old, current) {
		return fmt.Errorf("%s changed while applying patches; refusing to publish", destination)
	}
	if err := validateReplacement(ctx, destination, current); err != nil {
		return err
	}

	backupDir, err := os.MkdirTemp(filepath.Dir(destination), ".src-backup-")
	if err != nil {
		return err
	}
	// Never recursively remove the backup unless publication succeeded.
	defer os.Remove(backupDir)
	backup := filepath.Join(backupDir, "src")
	if err := os.Rename(destination, backup); err != nil {
		return err
	}
	if err := os.Rename(checkout, destination); err != nil {
		if rollbackErr := os.Rename(backup, destination); rollbackErr != nil {
			return errors.Join(err, fmt.Errorf("rollback failed; old checkout remains at %s: %w", backup, rollbackErr))
		}
		return err
	}
	if err := os.RemoveAll(backupDir); err != nil {
		slog.WarnContext(ctx, "Could not remove superseded checkout backup", "path", backupDir, "error", err)
	}
	return nil
}

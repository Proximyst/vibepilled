package process

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
)

// Run starts a command in dir with the CLI's standard streams attached.
func Run(ctx context.Context, dir, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	slog.DebugContext(ctx, "Running command", "program", name, "dir", dir)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s: %w", cmd.String(), err)
	}
	return nil
}

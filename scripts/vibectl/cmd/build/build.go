package build

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/urfave/cli/v3"

	"vibepilled/vibectl/internal/process"
	"vibepilled/vibectl/internal/project"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:        "build",
		Usage:       "Build an Arch package from patched source",
		Description: "Run the Bash command configured as build in metadata.toml, from the patched src directory. Run apply first; the build recipe determines where the package is written.",
		ArgsUsage:   "<software>",
		Action:      project.Action(build),
	}
}

func build(ctx context.Context, p project.Project) error {
	script := p.Metadata.Build
	if strings.TrimSpace(script) == "" {
		return fmt.Errorf("%s: build must specify a Bash command string", p.Manifest())
	}
	checkout := p.Checkout()
	info, err := os.Stat(checkout)
	if errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("%s does not exist; run vibectl apply %s first", checkout, filepath.Base(p.Path))
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s is not a directory", checkout)
	}
	slog.InfoContext(ctx, "Building package", "project", filepath.Base(p.Path))
	return process.Run(ctx, checkout, "bash", "-c", script)
}

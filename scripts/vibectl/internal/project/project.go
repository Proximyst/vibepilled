package project

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/urfave/cli/v3"
)

type Metadata struct {
	Repo   string `toml:"repo"`
	Branch string `toml:"branch"`
	Commit string `toml:"commit"`
	Build  string `toml:"build"`
}

type Project struct {
	Path     string
	Metadata Metadata
}

func (p Project) Manifest() string { return filepath.Join(p.Path, "metadata.toml") }
func (p Project) Checkout() string { return filepath.Join(p.Path, "src") }

// Load reads a named project's metadata from the patch repository.
func Load(ctx context.Context, name string) (Project, error) {
	if filepath.Base(name) != name || name == "." || name == ".." {
		return Project{}, errors.New("software must be a directory name in this repository")
	}
	root, err := exec.CommandContext(ctx, "git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return Project{}, fmt.Errorf("find patch repository root: %w", err)
	}
	p := Project{Path: filepath.Join(strings.TrimSuffix(string(root), "\n"), name)}
	if _, err := toml.DecodeFile(p.Manifest(), &p.Metadata); err != nil {
		return Project{}, fmt.Errorf("%s: %w", p.Manifest(), err)
	}
	return p, nil
}

// Action loads the named project's metadata before running its command.
func Action(action func(context.Context, Project) error) cli.ActionFunc {
	return func(ctx context.Context, cmd *cli.Command) error {
		if cmd.Args().Len() != 1 {
			return fmt.Errorf("usage: vibectl %s <software>", cmd.Name)
		}
		p, err := Load(ctx, cmd.Args().First())
		if err != nil {
			return err
		}
		return action(ctx, p)
	}
}

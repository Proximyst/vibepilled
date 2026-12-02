package pr

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/urfave/cli/v3"

	"vibepilled/vibectl/internal/patchstack"
	"vibepilled/vibectl/internal/project"
)

func Command() *cli.Command {
	return &cli.Command{
		Name:        "pr",
		Usage:       "Manage patches imported from GitHub pull requests",
		Description: "Import GitHub pull requests as Git mailbox patches. Imported patches store their source URL and checksum so they can be refreshed without overwriting local edits.",
		Commands: []*cli.Command{
			{
				Name:        "import",
				Usage:       "Import a public GitHub PR as a numbered patch",
				ArgsUsage:   "<software> <PR number or URL>",
				Description: "Append a patch to the end of the stack, preserving the PR's commits. A bare number resolves against the project's GitHub upstream; a full public GitHub PR URL also works.",
				Action:      importPR,
			},
			{
				Name:        "refresh",
				Usage:       "Update patches from their recorded GitHub PRs",
				ArgsUsage:   "<software> [PR number or URL]",
				Description: "Refresh all tracked PR patches, or just the specified PR. Keep filenames and stack order; refuse to overwrite locally edited patches.",
				Action:      refreshPRs,
			},
		},
	}
}

func readStack(dir string) ([]trackedPatch, int, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0, err
	}
	var tracked []trackedPatch
	last := 0
	for _, entry := range entries {
		name := entry.Name()
		last = max(last, patchstack.Number(name))
		if !entry.Type().IsRegular() || filepath.Ext(name) != ".patch" {
			continue
		}
		p, err := readTracking(filepath.Join(dir, name), false)
		if err != nil {
			return nil, 0, err
		}
		if p.source != "" {
			tracked = append(tracked, p)
		}
	}
	return tracked, last, nil
}

func importPR(ctx context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() != 2 {
		return fmt.Errorf("usage: vibectl pr import <software> <PR number or URL>")
	}
	p, err := project.Load(ctx, cmd.Args().First())
	if err != nil {
		return err
	}
	source, number, err := parseSource(p.Metadata.Repo, cmd.Args().Get(1))
	if err != nil {
		return err
	}
	dir := filepath.Join(p.Path, "patches")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	tracked, last, err := readStack(dir)
	if err != nil {
		return err
	}
	for _, patch := range tracked {
		if patch.source == source {
			return fmt.Errorf("%s is already tracked in %s; use pr refresh", source, patch.path)
		}
	}
	if last == patchstack.MaxNumber {
		return fmt.Errorf("%s: no numbered patch slots left", dir)
	}
	mailbox, err := download(ctx, source)
	if err != nil {
		return err
	}
	patch := trackedPatch{
		path:   filepath.Join(dir, fmt.Sprintf("%04d-pr-%d.patch", last+1, number)),
		source: source,
		digest: fmt.Sprintf("%x", sha256.Sum256(mailbox)),
	}
	if err := writePatch(patch, mailbox, nil); err != nil {
		return err
	}
	slog.InfoContext(ctx, "Imported PR patch", "pr", source, "path", patch.path)
	return nil
}

func refreshPRs(ctx context.Context, cmd *cli.Command) error {
	if cmd.Args().Len() < 1 || cmd.Args().Len() > 2 {
		return fmt.Errorf("usage: vibectl pr refresh <software> [PR number or URL]")
	}
	p, err := project.Load(ctx, cmd.Args().First())
	if err != nil {
		return err
	}
	var source string
	if cmd.Args().Len() == 2 {
		source, _, err = parseSource(p.Metadata.Repo, cmd.Args().Get(1))
		if err != nil {
			return err
		}
	}
	tracked, _, err := readStack(filepath.Join(p.Path, "patches"))
	if err != nil {
		return err
	}
	found := false
	for _, patch := range tracked {
		if source != "" && patch.source != source {
			continue
		}
		found = true
		mailbox, err := download(ctx, patch.source)
		if err != nil {
			return err
		}
		if err := refreshPatch(ctx, patch, mailbox); err != nil {
			return err
		}
	}
	if !found && source != "" {
		return fmt.Errorf("%s is not tracked for %s", source, cmd.Args().First())
	}
	if !found {
		slog.InfoContext(ctx, "No tracked PR patches", "project", cmd.Args().First())
	}
	return nil
}

func refreshPatch(ctx context.Context, patch trackedPatch, mailbox []byte) error {
	digest := fmt.Sprintf("%x", sha256.Sum256(mailbox))
	if digest == patch.digest {
		if err := patch.verify(); err != nil {
			return err
		}
		slog.InfoContext(ctx, "PR patch is up to date", "pr", patch.source, "path", patch.path)
		return nil
	}
	replacement := patch
	replacement.digest = digest
	if err := writePatch(replacement, mailbox, &patch); err != nil {
		return err
	}
	slog.InfoContext(ctx, "Refreshed PR patch", "pr", patch.source, "path", patch.path)
	return nil
}

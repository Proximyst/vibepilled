package cmd

import (
	"fmt"
	"log/slog"
	"strings"

	"github.com/urfave/cli/v3"

	"vibepilled/vibectl/cmd/apply"
	"vibepilled/vibectl/cmd/build"
	"vibepilled/vibectl/cmd/extract"
	"vibepilled/vibectl/cmd/pr"
)

func Root(level *slog.LevelVar) *cli.Command {
	return &cli.Command{
		Name:        "vibectl",
		Usage:       "Manage patch stacks",
		Description: "Manage local patch stacks: apply patches, build packages, extract source commits, or import and refresh GitHub PRs. Use 'vibectl help <command>' for details.",
		Flags: []cli.Flag{
			&cli.StringFlag{
				Name:  "log-level",
				Usage: "Minimum log level (debug, info, warn, error)",
				Value: "info",
				Validator: func(value string) error {
					switch strings.ToLower(value) {
					case "debug":
						level.Set(slog.LevelDebug)
					case "info":
						level.Set(slog.LevelInfo)
					case "warn":
						level.Set(slog.LevelWarn)
					case "error":
						level.Set(slog.LevelError)
					default:
						return fmt.Errorf("unknown log level %q; use debug, info, warn, or error", value)
					}
					return nil
				},
			},
		},
		Commands: []*cli.Command{
			apply.Command(),
			build.Command(),
			extract.Command(),
			pr.Command(),
		},
	}
}

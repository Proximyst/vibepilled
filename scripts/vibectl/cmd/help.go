package cmd

import (
	"context"

	"github.com/urfave/cli/v3"
)

func init() {
	cli.ShowCommandHelp = showCommandHelp
}

func showCommandHelp(ctx context.Context, command *cli.Command, topic string) error {
	// urfave treats the first positional argument as a help topic, even on a leaf.
	if command.Bool("help") && len(command.VisibleCommands()) == 0 {
		if lineage := command.Lineage(); len(lineage) > 1 {
			return cli.DefaultShowCommandHelp(ctx, lineage[1], command.Name)
		}
	}

	// The built-in help action passes only the first topic to this hook.
	args := command.Args().Slice()
	if len(args) > 2 && (args[0] == "help" || args[0] == "h") && args[1] == topic {
		for _, next := range args[2:] {
			child := command.Command(topic)
			if child == nil {
				break
			}
			command, topic = child, next
		}
	}
	return cli.DefaultShowCommandHelp(ctx, command, topic)
}

package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/lmittmann/tint"

	"vibepilled/vibectl/cmd"
)

func main() {
	level := new(slog.LevelVar)
	stderr, err := os.Stderr.Stat()
	slog.SetDefault(slog.New(tint.NewTextHandler(os.Stderr, &tint.Options{
		Level:   level,
		NoColor: err != nil || stderr.Mode()&os.ModeCharDevice == 0 || os.Getenv("NO_COLOR") != "",
	})))

	if err := cmd.Root(level).Run(context.Background(), os.Args); err != nil {
		slog.Error("Command failed", "err", err)
		os.Exit(1)
	}
}

package cli

import (
	"context"
	"errors"
	"flag"
	"io"
	"os"

	"github.com/linkrjr/infrastructure/internal/stack"
)

// downStack is swapped in tests.
var downStack = realDown

func realDown(ctx context.Context, volumes bool, stdout, stderr io.Writer) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	return stack.ForDir(dir).Down(ctx, volumes, stdout, stderr)
}

func down(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("down", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	volumes := fs.Bool("volumes", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return errors.New("usage: devstack down [--volumes]")
	}
	return downStack(context.Background(), *volumes, stdout, os.Stderr)
}

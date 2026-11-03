package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// listModels and pullModels are swapped in tests.
var (
	listModels = realListModels
	pullModels = realPullModels
)

func realListModels(ctx context.Context, dir string) ([]stack.Model, error) {
	return stack.ForDir(dir).Models(ctx)
}

func realPullModels(ctx context.Context, dir string, sp config.Resolved, models []string, progress io.Writer) error {
	return stack.ForDir(dir).PullModels(ctx, sp, models, progress)
}

const ollamaUsage = "usage: devstack ollama ls | devstack ollama pull <model>..."

func ollama(args []string, stdout io.Writer) error {
	switch {
	case len(args) == 1 && args[0] == "ls":
		return ollamaLs(stdout)
	case len(args) > 1 && args[0] == "pull":
		return ollamaPull(args[1:], stdout)
	}
	return errors.New(ollamaUsage)
}

// requireOllama fails unless the project's ollama container is running.
func requireOllama(ctx context.Context, dir string) error {
	cs, err := containers(ctx, dir)
	if err != nil {
		return err
	}
	if serviceStates(cs)["ollama"] != "running" {
		return errors.New("ollama is not running in this project: start it with `devstack up ollama`")
	}
	return nil
}

func ollamaLs(stdout io.Writer) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := requireOllama(ctx, dir); err != nil {
		return err
	}
	models, err := listModels(ctx, dir)
	if err != nil {
		return err
	}
	if len(models) == 0 {
		fmt.Fprintln(stdout, "no models")
		return nil
	}
	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tSIZE\tMODIFIED")
	for _, m := range models {
		fmt.Fprintf(tw, "%s\t%s\t%s\n", m.Name, m.Size, m.Modified)
	}
	return tw.Flush()
}

func ollamaPull(args []string, stdout io.Writer) error {
	var models []string
	for _, m := range args {
		switch {
		case strings.TrimSpace(m) == "":
			return errors.New("model names must not be empty")
		// ollama would read a leading dash as one of its own flags.
		case strings.HasPrefix(strings.TrimSpace(m), "-"):
			return fmt.Errorf("model name %q must not start with \"-\"", m)
		case !slices.Contains(models, m):
			models = append(models, m)
		}
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := requireOllama(ctx, dir); err != nil {
		return err
	}
	specs, err := config.Resolve([]string{"ollama"}, nil)
	if err != nil {
		return err
	}
	err = pullModels(ctx, dir, specs[0], models, stdout)
	if errors.Is(err, context.Canceled) {
		return errors.New("interrupted: a download already started continues in Ollama")
	}
	return err
}

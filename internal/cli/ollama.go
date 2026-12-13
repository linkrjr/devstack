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

func realListModels(ctx context.Context, dir string, sp config.Resolved) ([]stack.Model, error) {
	if sp.Host {
		return stack.HostModels(ctx, sp.Values.Port["api"])
	}
	specs := []config.Resolved{sp}
	if err := expose(specs, dir); err != nil {
		return nil, err
	}
	return stack.ForDir(dir).Models(ctx, specs[0])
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

// ollamaTarget is the project's Ollama: the running container, else the
// host Ollama when devstack.yaml has `host: true`. It fails, suggesting
// `devstack up ollama`, when neither is reachable.
func ollamaTarget(ctx context.Context, dir string) (config.Resolved, error) {
	cs, err := containers(ctx, dir)
	if err != nil {
		return config.Resolved{}, err
	}
	if serviceStates(cs)["ollama"] == "running" {
		specs, err := config.Resolve([]string{"ollama"}, nil)
		if err != nil {
			return config.Resolved{}, err
		}
		return specs[0], nil
	}
	file, err := config.Load(dir)
	if err != nil {
		return config.Resolved{}, err
	}
	specs, err := config.Resolve(nil, file)
	if err != nil {
		return config.Resolved{}, err
	}
	for _, sp := range specs {
		if sp.Service.Name != "ollama" || !sp.Host {
			continue
		}
		if !hostOllamaReachable(ctx, sp.Values.Port["api"]) {
			return config.Resolved{}, notRunning(fmt.Sprintf("the host Ollama does not answer on port %d: start it, or run `devstack up ollama`", sp.Values.Port["api"]))
		}
		return sp, nil
	}
	return config.Resolved{}, notRunning("ollama is not running in this project: start it with `devstack up ollama`")
}

// notRunning is ollamaTarget's error for an Ollama that is not there, as
// opposed to one it cannot ask.
type notRunning string

func (e notRunning) Error() string { return string(e) }

func ollamaLs(stdout io.Writer) error {
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	sp, err := ollamaTarget(ctx, dir)
	if err != nil {
		return err
	}
	models, err := listModels(ctx, dir, sp)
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
	sp, err := ollamaTarget(ctx, dir)
	if err != nil {
		return err
	}
	err = pullModels(ctx, dir, sp, models, stdout)
	if errors.Is(err, context.Canceled) {
		return errors.New("interrupted: a download already started continues in Ollama")
	}
	if err != nil {
		return err
	}
	// A litellm on postgres learns the models that were just pulled.
	return syncLiteLLM(ctx, dir, []config.Resolved{sp}, stdout)
}

package stack

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"golang.org/x/term"

	"github.com/linkrjr/infrastructure/internal/config"
)

// pullModels makes every model in each spec's model list available, in list
// order. A model is pulled only when `ollama show` does not know it, so
// models kept in the volume are not downloaded again. A failed pull stops
// the run and leaves the server and the models already pulled in place.
// Model names go to ollama as exec arguments, never through a shell.
func (s Stack) pullModels(ctx context.Context, specs []config.Resolved, progress io.Writer) error {
	for _, sp := range specs {
		container := sp.Containers()[0].Name
		for _, model := range sp.Values.Models {
			exec := func(stdout io.Writer, verb string) error {
				return s.Compose(ctx, nil, stdout, stdout, "exec", "-T", container, "ollama", verb, model)
			}
			if exec(io.Discard, "show") == nil {
				fmt.Fprintf(progress, "  %s: %s ready\n", sp.Service.Name, model)
				continue
			}
			fmt.Fprintf(progress, "  %s: pulling %s\n", sp.Service.Name, model)
			began := time.Now()
			// On a terminal ollama draws its own live progress. Its output is
			// kept for the error message either way.
			var out bytes.Buffer
			sink := io.Writer(&out)
			if isTerminal(progress) {
				sink = io.MultiWriter(&out, progress)
			}
			if err := exec(sink, "pull"); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return fmt.Errorf("%s: cannot pull model %q: %s (the %s container keeps running)",
					sp.Service.Name, model, lastLine(out.String(), err), container)
			}
			fmt.Fprintf(progress, "  %s: %s pulled (%s)\n", sp.Service.Name, model, time.Since(began).Round(time.Second))
		}
	}
	return ctx.Err()
}

// isTerminal is a variable so tests can stand in for a terminal.
var isTerminal = func(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd()))
}

// lastLine is the last non-empty line of ollama's output, or err when there is none.
func lastLine(out string, err error) string {
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(out), "\r", "\n"), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return last
	}
	return err.Error()
}

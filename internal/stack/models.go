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
		if len(sp.Values.Models) == 0 {
			continue
		}
		t := s.modelTarget(ctx, sp)
		for _, model := range sp.Values.Models {
			if t.has(model) {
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
			if err := t.pull(model, sink); err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return fmt.Errorf("%s: cannot pull model %q: %s (%s)", sp.Service.Name, model, lastLine(out.String(), err), t.keeps)
			}
			fmt.Fprintf(progress, "  %s: %s pulled (%s)\n", sp.Service.Name, model, time.Since(began).Round(time.Second))
		}
	}
	return ctx.Err()
}

// modelTarget is the Ollama a spec's models go to: has tells whether a model
// is downloaded, pull downloads it, keeps says what keeps running if that fails.
type modelTarget struct {
	has   func(model string) bool
	pull  func(model string, out io.Writer) error
	keeps string
}

func (s Stack) modelTarget(ctx context.Context, sp config.Resolved) modelTarget {
	if sp.Host {
		api := hostOllama(sp.Values.Port["api"])
		return modelTarget{
			has:   func(m string) bool { return api.has(ctx, m) },
			pull:  func(m string, out io.Writer) error { return api.pull(ctx, m, out) },
			keeps: "the host Ollama keeps running",
		}
	}
	container := sp.Containers()[0].Name
	exec := func(stdout io.Writer, verb, model string) error {
		return s.Compose(ctx, nil, stdout, stdout, "exec", "-T", container, "ollama", verb, model)
	}
	return modelTarget{
		has:   func(m string) bool { return exec(io.Discard, "show", m) == nil },
		pull:  func(m string, out io.Writer) error { return exec(out, "pull", m) },
		keeps: fmt.Sprintf("the %s container keeps running", container),
	}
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

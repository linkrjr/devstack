package stack

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/linkrjr/infrastructure/internal/config"
)

// Model is one model downloaded into an Ollama, as `ollama list` shows it.
type Model struct{ Name, Size, Modified string }

// columnGap splits `ollama list` columns; values such as "2.0 GB" hold single spaces only.
var columnGap = regexp.MustCompile(`\s{2,}`)

// Models lists the models in the project's ollama container.
func (s Stack) Models(ctx context.Context) ([]Model, error) {
	var out, errb bytes.Buffer
	if err := s.Compose(ctx, nil, &out, &errb, "exec", "-T", "ollama", "ollama", "list"); err != nil {
		return nil, fmt.Errorf("cannot list models: %w: %s", err, strings.TrimSpace(errb.String()))
	}
	var models []Model
	for i, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		cols := columnGap.Split(strings.TrimSpace(line), -1)
		if i == 0 || len(cols) < 4 { // header
			continue
		}
		models = append(models, Model{cols[0], cols[2], cols[3]})
	}
	return models, nil
}

// PullModels downloads models into the Ollama of sp, printing what Up prints
// for the models it pulls. Nothing else is started or changed.
func (s Stack) PullModels(ctx context.Context, sp config.Resolved, models []string, progress io.Writer) error {
	sp.Values.Models = models
	return s.pullModels(ctx, []config.Resolved{sp}, progress)
}

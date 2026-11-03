package stack

import (
	"context"
	"fmt"
	"io"
	"net"
	"strings"

	"github.com/linkrjr/infrastructure/internal/config"
)

// Models lists the models in the project's ollama container, through the
// host port Compose published for its API.
func (s Stack) Models(ctx context.Context) ([]Model, error) {
	var out strings.Builder
	if err := s.Compose(ctx, nil, &out, io.Discard, "port", "ollama", "11434"); err != nil {
		return nil, fmt.Errorf("cannot find the ollama API port: %w", err)
	}
	_, port, err := net.SplitHostPort(strings.TrimSpace(out.String()))
	if err != nil {
		return nil, fmt.Errorf("cannot find the ollama API port in %q", strings.TrimSpace(out.String()))
	}
	return ollamaAPI{"http://localhost:" + port}.models(ctx)
}

// HostModels lists the models in the Ollama listening on the host's port.
func HostModels(ctx context.Context, port int) ([]Model, error) {
	return hostOllama(port).models(ctx)
}

// PullModels downloads models into the Ollama of sp, printing what Up prints
// for the models it pulls. Nothing else is started or changed.
func (s Stack) PullModels(ctx context.Context, sp config.Resolved, models []string, progress io.Writer) error {
	sp.Values.Models = models
	return s.pullModels(ctx, []config.Resolved{sp}, progress)
}

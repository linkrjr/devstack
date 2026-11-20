package stack

import (
	"context"
	"fmt"
	"io"
	neturl "net/url"

	"github.com/linkrjr/infrastructure/internal/config"
)

// Models lists the models in the project's ollama container, through the
// proxy on the loopback address. sp must be exposed (see config.Resolved.Expose).
func (s Stack) Models(ctx context.Context, sp config.Resolved) ([]Model, error) {
	base, host, err := proxyEndpoint(sp.Values.URL["api"])
	if err != nil {
		return nil, fmt.Errorf("cannot find the ollama API URL in %q", sp.Values.URL["api"])
	}
	return ollamaAPI{base: base, host: host}.models(ctx)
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

// proxyEndpoint is where to dial the proxy for a service URL: on the loopback
// address at the URL's port (80 without one), and the host to send in the
// Host header, port included.
func proxyEndpoint(rawURL string) (base, host string, err error) {
	u, err := neturl.Parse(rawURL)
	if err != nil || u.Host == "" {
		return "", "", fmt.Errorf("invalid URL %q", rawURL)
	}
	port := u.Port()
	if port == "" {
		port = "80"
	}
	return "http://127.0.0.1:" + port, u.Host, nil
}

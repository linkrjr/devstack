package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// syncLiteLLMModels is swapped in tests.
var syncLiteLLMModels = realSyncLiteLLMModels

func realSyncLiteLLMModels(ctx context.Context, dir string, ll, ollama config.Resolved, names []string, progress io.Writer) error {
	return stack.ForDir(dir).SyncLiteLLMModels(ctx, ll, ollama, names, progress)
}

// syncLiteLLM adds the project's Ollama models to the litellm that runs in
// postgres mode, if there is one and the project's Ollama is reachable: the
// Ollama in specs, else the running container or the host one devstack.yaml
// names. Otherwise it does nothing and prints nothing. The litellm is read from
// what runs: its recorded settings say whether it keeps its data in postgres,
// and hold its master key.
func syncLiteLLM(ctx context.Context, dir string, specs []config.Resolved, progress io.Writer) error {
	cs, err := containers(ctx, dir)
	if err != nil {
		return err
	}
	if serviceStates(cs)["litellm"] != "running" {
		return nil
	}
	recorded, err := settingsOf(ctx, dir)
	if err != nil {
		return err
	}
	st, ok := recorded["litellm"]
	if !ok || st.Database != "postgres" {
		return nil
	}
	ollama, ok, err := reachableOllama(ctx, dir, specs)
	if err != nil || !ok {
		return err
	}
	models, err := listModels(ctx, dir, ollama)
	if err != nil {
		return fmt.Errorf("litellm: cannot list ollama's models: %w", err)
	}
	var names []string
	for _, m := range models {
		names = append(names, m.Name)
	}
	lls, err := config.Resolve([]string{"litellm"}, nil)
	if err != nil {
		return err
	}
	ll := lls[0]
	ll.Database, ll.Version = st.Database, st.Version
	maps.Copy(ll.Values.Cred, st.Credentials)
	exposed := []config.Resolved{ll}
	if err := expose(exposed, dir); err != nil {
		return err
	}
	return syncLiteLLMModels(ctx, dir, exposed[0], ollama, names, progress)
}

// reachableOllama is the project's Ollama when it can be listed: the one in
// specs, else the running container or the host one that answers. It reports
// false, not an error, when there is none.
func reachableOllama(ctx context.Context, dir string, specs []config.Resolved) (config.Resolved, bool, error) {
	if i := slices.IndexFunc(specs, func(r config.Resolved) bool { return r.Service.Name == "ollama" }); i >= 0 {
		sp := specs[i]
		return sp, !sp.Host || hostOllamaReachable(ctx, sp.Values.Port["api"]), nil
	}
	sp, err := ollamaTarget(ctx, dir)
	var none notRunning
	if errors.As(err, &none) {
		return config.Resolved{}, false, nil
	}
	return sp, err == nil, err
}

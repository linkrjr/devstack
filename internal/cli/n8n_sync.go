package cli

import (
	"context"
	"errors"
	"io"
	"maps"
	"strings"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// addN8NCredentials is swapped in tests.
var addN8NCredentials = realAddN8NCredentials

// importN8NWorkflows is swapped in tests.
var importN8NWorkflows = realImportN8NWorkflows

func realImportN8NWorkflows(ctx context.Context, dir string, n8n config.Resolved, progress io.Writer) error {
	return stack.ForDir(dir).ImportN8NWorkflows(ctx, n8n, progress)
}

func realAddN8NCredentials(ctx context.Context, dir string, n8n config.Resolved, creds []stack.N8NCredential, progress io.Writer) error {
	return stack.ForDir(dir).AddN8NCredentials(ctx, n8n, creds, progress)
}

// syncN8N brings the n8n that runs in the project up to date with the project:
// it adds the credentials n8n lacks to the services that run, then imports the
// workflow files n8n lacks. It does nothing, and prints nothing, when no n8n
// runs. The n8n is read from what
// runs: its recorded settings hold the owner email it was created with; the
// password is devstack.yaml's, since n8n is given only its hash.
func syncN8N(ctx context.Context, dir string, file *config.File, progress io.Writer) error {
	cs, err := containers(ctx, dir)
	if err != nil {
		return err
	}
	if serviceStates(cs)["n8n"] != "running" {
		return nil
	}
	recorded, err := settingsOf(ctx, dir)
	if err != nil {
		return err
	}
	hostOllama, err := hostOllamaPort(ctx, cs, file)
	if err != nil {
		return err
	}
	creds := stack.N8NCredentials(cs, recorded, stack.ProxyLabel(dir), hostOllama)
	n8n, err := runningLoginService("n8n", dir, file, recorded)
	if err != nil {
		return err
	}
	if len(creds) > 0 {
		if err := addN8NCredentials(ctx, dir, n8n, creds, progress); err != nil {
			return err
		}
	}
	if n8n.Workflows == "" {
		return nil
	}
	if err := importN8NWorkflows(ctx, dir, n8n, progress); err != nil {
		// One line per workflow file that failed; each gets the prefix.
		return errors.New(strings.ReplaceAll(err.Error(), "\n", "\ndevstack: "))
	}
	return nil
}

// runningLoginService is the n8n or activepieces of the project as it was created
// (its recorded login email), exposed.
func runningLoginService(name, dir string, file *config.File, recorded map[string]stack.Settings) (config.Resolved, error) {
	found, err := config.Resolve([]string{name}, file)
	if err != nil {
		return config.Resolved{}, err
	}
	svc := found[0]
	maps.Copy(svc.Values.Cred, recorded[name].Credentials)
	exposed := []config.Resolved{svc}
	if err := expose(exposed, dir); err != nil {
		return config.Resolved{}, err
	}
	return exposed[0], nil
}

// hostOllamaPort is the API port of the Ollama devstack.yaml runs on the host
// when it answers and the project has no Ollama container, else 0.
func hostOllamaPort(ctx context.Context, cs []stack.Container, file *config.File) (int, error) {
	if _, ok := serviceStates(cs)["ollama"]; ok || file == nil {
		return 0, nil
	}
	fromFile, err := config.Resolve(nil, file)
	if err != nil {
		return 0, err
	}
	for _, r := range fromFile {
		if r.Service.Name == "ollama" && r.Host && hostOllamaReachable(ctx, r.Values.Port["api"]) {
			return r.Values.Port["api"], nil
		}
	}
	return 0, nil
}

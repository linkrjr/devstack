package stack

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
)

// liteLLMModel is one entry of the proxy config's model_list.
type liteLLMModel struct {
	Name   string            `json:"model_name"`
	Params map[string]string `json:"litellm_params"`
}

// liteLLMModels are the routes devstack puts in the proxy config of sp when
// it creates the container, given the stack specs.
func liteLLMModels(sp config.Resolved, specs []config.Resolved) []liteLLMModel {
	models := []liteLLMModel{}
	started := false
	for _, o := range specs {
		if o.Service.Name == "ollama" {
			models, started = append(models, ollamaRoutes(o)...), true
		}
	}
	if !started && sp.Ollama != nil {
		models = append(models, ollamaRoutes(*sp.Ollama)...)
	}
	return models
}

// ollamaRoutes route every `ollama/<model>` to o's Ollama through a wildcard
// (so models pulled later work), and each model in o's list under its bare
// name. A container Ollama is reached at its stack-network name and port, a
// host one through host.docker.internal.
func ollamaRoutes(o config.Resolved) []liteLLMModel {
	base := fmt.Sprintf("http://host.docker.internal:%d", o.Values.Port["api"])
	if !o.Host {
		base = fmt.Sprintf("http://%s:%d", o.Service.Containers[0].Name, o.Service.Containers[0].Routes[0].Port)
	}
	route := func(name, model string) liteLLMModel {
		return liteLLMModel{Name: name, Params: map[string]string{"model": model, "api_base": base}}
	}
	out := []liteLLMModel{route("ollama/*", "ollama/*")}
	for _, m := range o.Values.Models {
		out = append(out, route(m, "ollama/"+m))
	}
	return out
}

// LiteLLMModelNames are the model names the litellm of specs routes when it is
// created with them (see liteLLMModels), for up and status to print. It is nil
// without litellm in specs.
func LiteLLMModelNames(specs []config.Resolved) []string {
	var names []string
	for _, sp := range specs {
		if sp.Service.Name == "litellm" {
			for _, m := range liteLLMModels(sp, specs) {
				names = append(names, m.Name)
			}
		}
	}
	return names
}

// liteLLMConfig is the proxy config devstack generates when it creates the
// litellm container. JSON is valid YAML, which the proxy reads. It holds no
// secret: the master key and API keys reach the proxy as environment variables.
func liteLLMConfig(sp config.Resolved, specs []config.Resolved) (string, error) {
	cfg := struct {
		ModelList []liteLLMModel `json:"model_list"`
	}{liteLLMModels(sp, specs)}
	b, err := json.MarshalIndent(cfg, "", "  ")
	return string(b), err
}

// addLiteLLMConfig hands the generated config to the litellm container, whose
// entrypoint writes it to a file.
func addLiteLLMConfig(svc *composeService, sp config.Resolved, specs []config.Resolved) error {
	cfg, err := liteLLMConfig(sp, specs)
	if err != nil {
		return fmt.Errorf("%s: %w", sp.Service.Name, err)
	}
	if svc.Environment == nil {
		svc.Environment = map[string]string{}
	}
	svc.Environment[catalog.LiteLLMConfigEnv] = escape(cfg)
	return nil
}

// liteLLMNoModels reports whether Up creates a litellm container (existing
// has the project's containers by name) that routes no model.
func liteLLMNoModels(specs []config.Resolved, existing map[string]bool) bool {
	for _, sp := range specs {
		if _, exists := existing["litellm"]; sp.Service.Name == "litellm" && !exists && len(liteLLMModels(sp, specs)) == 0 {
			return true
		}
	}
	return false
}

// printNoModelsNote tells the user that litellm has no models, and the two
// ways to add them.
func printNoModelsNote(w io.Writer) {
	fmt.Fprintln(w, "  litellm has no models: add `ollama` to the stack, or `model_list` to devstack.yaml, then run `devstack down` and `devstack up`")
}

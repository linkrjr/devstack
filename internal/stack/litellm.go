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
	return []liteLLMModel{}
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

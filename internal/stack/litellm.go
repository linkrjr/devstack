package stack

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"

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
	for _, e := range sp.ModelList {
		params := map[string]string{"model": e.Model}
		if e.APIBase != "" {
			params["api_base"] = e.APIBase
		}
		if e.APIKeyEnv != "" {
			params["api_key"] = "os.environ/" + liteLLMKeyPrefix + e.APIKeyEnv
		}
		models = append(models, liteLLMModel{Name: e.Name, Params: params})
	}
	return models
}

// liteLLMKeyPrefix prefixes the name of the container variable that carries the
// API key of a model_list entry, so that it cannot replace a variable the
// container or the proxy has a use for.
const liteLLMKeyPrefix = "DEVSTACK_KEY_"

// lookupEnv reads the environment `devstack up` runs in; swapped in tests.
var lookupEnv = os.LookupEnv

// checkLiteLLMKeys fails when Up creates a litellm container (existing has the
// project's containers by name) whose model_list names a key variable that is
// unset or empty. A litellm that already exists is left alone.
func checkLiteLLMKeys(specs []config.Resolved, existing map[string]bool) error {
	for _, sp := range specs {
		if _, exists := existing["litellm"]; sp.Service.Name != "litellm" || exists {
			continue
		}
		for _, e := range sp.ModelList {
			if v, _ := lookupEnv(e.APIKeyEnv); e.APIKeyEnv != "" && v == "" {
				return fmt.Errorf("litellm: model_list entry %q needs the environment variable %s, which is unset or empty: export it before `devstack up`", e.Name, e.APIKeyEnv)
			}
		}
	}
	return nil
}

// ollamaBase is where containers reach o's Ollama: a container one at its
// stack-network name and port, a host one through host.docker.internal.
func ollamaBase(o config.Resolved) string {
	if o.Host {
		return fmt.Sprintf("http://host.docker.internal:%d", o.Values.Port["api"])
	}
	return fmt.Sprintf("http://%s:%d", o.Service.Containers[0].Name, o.Service.Containers[0].Routes[0].Port)
}

// ollamaRoutes route every `ollama/<model>` to o's Ollama through a wildcard
// (so models pulled later work), and each model in o's list under its bare
// name. A container Ollama is reached at its stack-network name and port, a
// host one through host.docker.internal.
func ollamaRoutes(o config.Resolved) []liteLLMModel {
	base := ollamaBase(o)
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
		Settings  map[string]any `json:"litellm_settings,omitempty"`
	}{ModelList: liteLLMModels(sp, specs)}
	settings := map[string]any{}
	if sp.Cache {
		// Redis is reached at its stack-network name and port, like Ollama.
		redis, _ := catalogService("redis")
		settings["cache"] = true
		settings["cache_params"] = map[string]any{
			"type": "redis", "host": redis.Containers[0].Name, "port": redis.Containers[0].Ports[0].Container,
		}
	}
	if sp.Traces {
		settings["callbacks"] = []string{"otel"}
	}
	if len(settings) > 0 {
		cfg.Settings = settings
	}
	b, err := json.MarshalIndent(cfg, "", "  ")
	return string(b), err
}

// checkLiteLLMCache fails when a litellm of specs caches in redis but redis
// is neither among specs nor running (existing has the project's containers
// by name, true when running).
func checkLiteLLMCache(specs []config.Resolved, existing map[string]bool) error {
	for _, sp := range specs {
		if sp.Service.Name != "litellm" || !sp.Cache {
			continue
		}
		if !existing["redis"] && !slices.ContainsFunc(specs, func(o config.Resolved) bool { return o.Service.Name == "redis" }) {
			return fmt.Errorf("litellm: cache needs redis, which is not in the stack: add redis to devstack.yaml or start it with `devstack up redis`, or remove `cache: true`")
		}
	}
	return nil
}

// checkQueueService fails when an n8n of specs runs in queue mode but the
// service that holds its queue (redis) is neither among specs nor running.
func checkQueueService(specs []config.Resolved, existing map[string]bool) error {
	for _, sp := range specs {
		if !sp.Queue || sp.Service.Queue == nil {
			continue
		}
		need := sp.Service.Queue.Service
		if !existing[need] && !slices.ContainsFunc(specs, func(o config.Resolved) bool { return o.Service.Name == need }) {
			return fmt.Errorf("%s: queue mode needs %s, which is not in the stack: add %s to devstack.yaml or start it with `devstack up %s`, or remove `queue: true`", sp.Service.Name, need, need, need)
		}
	}
	return nil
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
	if sp.Traces {
		// lgtm's OTLP/HTTP receiver, at its stack-network name and container port.
		lgtm, _ := catalogService("lgtm")
		var port int
		for _, p := range lgtm.Ports() {
			if p.Name == "otlp_http" {
				port = p.Container
			}
		}
		svc.Environment["OTEL_EXPORTER"] = "otlp_http"
		svc.Environment["OTEL_ENDPOINT"] = fmt.Sprintf("http://%s:%d/v1/traces", lgtm.Containers[0].Name, port)
		svc.Environment["OTEL_SERVICE_NAME"] = "litellm"
	}
	// The keys are the only place their values go to: not the config, not a label.
	for _, e := range sp.ModelList {
		if v, _ := lookupEnv(e.APIKeyEnv); e.APIKeyEnv != "" && v != "" {
			svc.Environment[liteLLMKeyPrefix+e.APIKeyEnv] = escape(v)
		}
	}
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

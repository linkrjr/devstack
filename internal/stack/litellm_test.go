package stack

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
)

// liteLLMRoutes is the model_list of the config the litellm service of specs is created with.
func liteLLMRoutes(t *testing.T, specs ...config.Resolved) []liteLLMModel {
	t.Helper()
	var cfg struct {
		ModelList []liteLLMModel `json:"model_list"`
	}
	raw := definition(t, "p", specs...).Services["litellm"].Environment[catalog.LiteLLMConfigEnv]
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("config %q: %v", raw, err)
	}
	return cfg.ModelList
}

func route(name, model, base string) liteLLMModel {
	return liteLLMModel{Name: name, Params: map[string]string{"model": model, "api_base": base}}
}

func TestLiteLLMRoutesTheWildcardAndEachConfiguredModelBareToTheContainerOllamaAtItsNetworkName(t *testing.T) {
	ol := spec(t, "ollama")
	ol.Values.Models = []string{"llama3.2", "qwen3:4b"}
	got := liteLLMRoutes(t, spec(t, "litellm"), ol)
	want := []liteLLMModel{
		route("ollama/*", "ollama/*", "http://ollama:11434"),
		route("llama3.2", "ollama/llama3.2", "http://ollama:11434"),
		route("qwen3:4b", "ollama/qwen3:4b", "http://ollama:11434"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("model_list = %+v, want %+v", got, want)
	}
}

func TestLiteLLMRoutesToTheHostOllamaAtHostDockerInternalOnItsAPIPort(t *testing.T) {
	ol := spec(t, "ollama")
	ol.Host = true
	ol.Values.Port["api"] = 11500
	ol.Values.Models = []string{"llama3.2"}
	got := liteLLMRoutes(t, spec(t, "litellm"), ol)
	want := []liteLLMModel{
		route("ollama/*", "ollama/*", "http://host.docker.internal:11500"),
		route("llama3.2", "ollama/llama3.2", "http://host.docker.internal:11500"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("model_list = %+v, want %+v", got, want)
	}
}

func TestLiteLLMRoutesNothingWithoutOllamaInTheStack(t *testing.T) {
	if got := liteLLMRoutes(t, spec(t, "litellm"), spec(t, "redis")); len(got) != 0 {
		t.Errorf("model_list = %+v, want none", got)
	}
}

func TestLiteLLMWithOllamaStillRoutesTheWildcardWhenOllamaListsNoModels(t *testing.T) {
	ol := spec(t, "ollama")
	ol.Values.Models = nil
	got := liteLLMRoutes(t, spec(t, "litellm"), ol)
	if want := []liteLLMModel{route("ollama/*", "ollama/*", "http://ollama:11434")}; !reflect.DeepEqual(got, want) {
		t.Errorf("model_list = %+v, want %+v", got, want)
	}
}

func TestLiteLLMModelNamesAreTheWildcardThenTheBareOllamaModels(t *testing.T) {
	ol := spec(t, "ollama")
	ol.Values.Models = []string{"llama3.2", "qwen3"}
	if got, want := LiteLLMModelNames([]config.Resolved{spec(t, "litellm"), ol}), []string{"ollama/*", "llama3.2", "qwen3"}; !slices.Equal(got, want) {
		t.Errorf("names = %v, want %v", got, want)
	}
	if got := LiteLLMModelNames([]config.Resolved{spec(t, "litellm")}); len(got) != 0 {
		t.Errorf("names without ollama = %v, want none", got)
	}
	if got := LiteLLMModelNames([]config.Resolved{ol}); len(got) != 0 {
		t.Errorf("names without litellm = %v, want none", got)
	}
}

func TestLiteLLMRoutesToTheAlreadyRunningOllamaGivenWithItWhenOllamaIsNotBeingStarted(t *testing.T) {
	ol := spec(t, "ollama")
	ol.Values.Models = []string{"qwen3"}
	ll := spec(t, "litellm")
	ll.Ollama = &ol
	got := liteLLMRoutes(t, ll)
	want := []liteLLMModel{route("ollama/*", "ollama/*", "http://ollama:11434"), route("qwen3", "ollama/qwen3", "http://ollama:11434")}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("model_list = %+v, want %+v", got, want)
	}
	if names := LiteLLMModelNames([]config.Resolved{ll}); !slices.Equal(names, []string{"ollama/*", "qwen3"}) {
		t.Errorf("names = %v", names)
	}
}

func TestLiteLLMRoutesToTheHostOllamaThatIsAlreadyRunning(t *testing.T) {
	ol := spec(t, "ollama")
	ol.Host = true
	ll := spec(t, "litellm")
	ll.Ollama = &ol
	got := liteLLMRoutes(t, ll)
	if len(got) == 0 || got[0].Params["api_base"] != "http://host.docker.internal:11434" {
		t.Errorf("model_list = %+v, want routes to the host Ollama", got)
	}
}

func TestLiteLLMRoutesToTheOllamaBeingStartedRatherThanTheRunningOneGivenWithIt(t *testing.T) {
	running := spec(t, "ollama")
	running.Values.Models = []string{"old"}
	starting := spec(t, "ollama")
	starting.Values.Models = []string{"new"}
	ll := spec(t, "litellm")
	ll.Ollama = &running
	if names := LiteLLMModelNames([]config.Resolved{ll, starting}); !slices.Equal(names, []string{"ollama/*", "new"}) {
		t.Errorf("names = %v, want the ones of the Ollama being started", names)
	}
}

func TestUpDoesNotNoteNoModelsWhenAnAlreadyRunningOllamaIsRouted(t *testing.T) {
	ol := spec(t, "ollama")
	ll := spec(t, "litellm")
	ll.Ollama = &ol
	f := &fakeDocker{snapshots: [][]Container{healthy("ollama"), healthy("ollama", "litellm")}}
	progress, err := up(t, f, time.Second, ll)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(progress, "no models") {
		t.Errorf("progress notes no models:\n%s", progress)
	}
}

func TestUpDoesNotNoteNoModelsWhenOllamaIsInTheStack(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{nil, healthy("litellm", "ollama")}, present: map[string]bool{"llama3.2": true}}
	progress, err := up(t, f, time.Second, spec(t, "litellm"), resolved(t, "ollama", nil))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(progress, "no models") {
		t.Errorf("progress notes no models although ollama is in the stack:\n%s", progress)
	}
}

func TestDefinitionGivesLiteLLMTheMasterKeyAndAGeneratedConfigWithNoModels(t *testing.T) {
	sp := spec(t, "litellm")
	sp.Values.Cred["master_key"] = "sk-mine"
	svc := definition(t, "p", sp).Services["litellm"]
	if svc.Image != "ghcr.io/berriai/litellm:v1.113.4" {
		t.Errorf("image = %q, want ghcr.io/berriai/litellm:v1.113.4", svc.Image)
	}
	if svc.Environment["LITELLM_MASTER_KEY"] != "sk-mine" {
		t.Errorf("LITELLM_MASTER_KEY = %q, want sk-mine", svc.Environment["LITELLM_MASTER_KEY"])
	}
	var cfg struct {
		ModelList []any `json:"model_list"`
	}
	raw := svc.Environment[catalog.LiteLLMConfigEnv]
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatalf("%s = %q is not JSON (a YAML subset): %v", catalog.LiteLLMConfigEnv, raw, err)
	}
	if cfg.ModelList == nil || len(cfg.ModelList) != 0 {
		t.Errorf("model_list = %v, want an empty list (not null)", cfg.ModelList)
	}
	if strings.Contains(raw, "sk-mine") {
		t.Errorf("the generated config carries the master key: %s", raw)
	}
}

func TestDefinitionRoutesLiteLLMOnlyThroughTheProxyAtItsHostname(t *testing.T) {
	sp := spec(t, "litellm")
	sp.Values.Project = "app"
	svc := definition(t, "p", sp).Services["litellm"]
	if len(svc.Ports) != 0 {
		t.Errorf("ports = %v, want none published", svc.Ports)
	}
	if got := svc.Labels["traefik.http.services.p-litellm-api.loadbalancer.server.port"]; got != "4000" {
		t.Errorf("proxy port label = %q, want 4000", got)
	}
	if got := svc.Labels["devstack.hosts"]; got != "litellm.app.localhost" {
		t.Errorf("devstack.hosts = %q, want litellm.app.localhost", got)
	}
}

func TestDefinitionKeepsNoVolumeForLiteLLM(t *testing.T) {
	f := definition(t, "p", spec(t, "litellm"))
	if len(f.Services["litellm"].Volumes) != 0 || len(f.Volumes) != 0 {
		t.Errorf("volumes = %v / %v, want none: nothing is kept across down", f.Services["litellm"].Volumes, f.Volumes)
	}
}

func TestDefinitionEscapesDollarsInLiteLLMsEntrypointForCompose(t *testing.T) {
	e := strings.Join(definition(t, "p", spec(t, "litellm")).Services["litellm"].Entrypoint, " ")
	if !strings.Contains(e, "$$"+catalog.LiteLLMConfigEnv) {
		t.Errorf("entrypoint %q does not escape the config variable", e)
	}
}

func TestUpNotesThatLiteLLMHasNoModelsWhenItCreatesTheContainer(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{nil, healthy("litellm")}}
	progress, err := up(t, f, time.Second, spec(t, "litellm"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(progress, "litellm has no models"); n != 1 {
		t.Fatalf("progress has %d no-models notes, want 1:\n%s", n, progress)
	}
	for _, want := range []string{"ollama", "model_list", "devstack.yaml"} {
		if !strings.Contains(progress, want) {
			t.Errorf("note lacks %q:\n%s", want, progress)
		}
	}
}

func TestUpDoesNotRepeatTheNoModelsNoteForALiteLLMThatAlreadyExists(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{healthy("litellm")}}
	progress, err := up(t, f, time.Second, spec(t, "litellm"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(progress, "no models") {
		t.Errorf("progress mentions no models for a litellm that was not created:\n%s", progress)
	}
}

func TestUpPrintsNoModelsNoteForNoOtherService(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{nil, healthy("redis")}}
	progress, err := up(t, f, time.Second, spec(t, "redis"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(progress, "no models") {
		t.Errorf("progress = %q", progress)
	}
}

package stack

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/catalog"
)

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

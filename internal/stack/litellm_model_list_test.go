package stack

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
)

const secretKey = "sk-ant-the-secret-value$with-dollar"

// withEnv makes the environment devstack up runs in hold vars (and nothing else).
func withEnv(t *testing.T, vars map[string]string) {
	t.Helper()
	old := lookupEnv
	lookupEnv = func(k string) (string, bool) { v, ok := vars[k]; return v, ok }
	t.Cleanup(func() { lookupEnv = old })
}

func litellmWith(t *testing.T, entries ...config.ModelEntry) config.Resolved {
	t.Helper()
	sp := spec(t, "litellm")
	sp.ModelList = entries
	return sp
}

var (
	claude = config.ModelEntry{Name: "claude", Model: "anthropic/claude-sonnet-5-5", APIKeyEnv: "ANTHROPIC_API_KEY"}
	lmstd  = config.ModelEntry{Name: "local-lmstudio", Model: "openai/qwen3", APIBase: "http://host.docker.internal:1234/v1"}
)

func TestLiteLLMRoutesEachModelListEntryUnderItsNameToItsModelWithAPIBaseAndKeyFromTheEnvironment(t *testing.T) {
	withEnv(t, map[string]string{"ANTHROPIC_API_KEY": secretKey})
	got := liteLLMRoutes(t, litellmWith(t, claude, lmstd))
	want := []liteLLMModel{
		{Name: "claude", Params: map[string]string{"model": "anthropic/claude-sonnet-5-5", "api_key": "os.environ/DEVSTACK_KEY_ANTHROPIC_API_KEY"}},
		{Name: "local-lmstudio", Params: map[string]string{"model": "openai/qwen3", "api_base": "http://host.docker.internal:1234/v1"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("model_list = %+v, want %+v", got, want)
	}
}

func TestLiteLLMRoutesTheModelListAfterOllamasRoutes(t *testing.T) {
	ol := spec(t, "ollama")
	ol.Values.Models = []string{"llama3.2"}
	var names []string
	for _, m := range liteLLMRoutes(t, litellmWith(t, lmstd), ol) {
		names = append(names, m.Name)
	}
	if want := []string{"ollama/*", "llama3.2", "local-lmstudio"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
}

func TestLiteLLMModelNamesIncludeTheModelListNames(t *testing.T) {
	ol := spec(t, "ollama")
	ol.Values.Models = []string{"qwen3"}
	got := LiteLLMModelNames([]config.Resolved{litellmWith(t, claude, lmstd), ol})
	if want := []string{"ollama/*", "qwen3", "claude", "local-lmstudio"}; !reflect.DeepEqual(got, want) {
		t.Errorf("names = %v, want %v", got, want)
	}
	if got := LiteLLMModelNames([]config.Resolved{litellmWith(t, lmstd)}); !reflect.DeepEqual(got, []string{"local-lmstudio"}) {
		t.Errorf("names without ollama = %v", got)
	}
}

func TestDefinitionPassesTheKeyValueOnlyAsAContainerEnvironmentVariable(t *testing.T) {
	withEnv(t, map[string]string{"ANTHROPIC_API_KEY": secretKey})
	f := definition(t, "p", litellmWith(t, claude))
	svc := f.Services["litellm"]
	// "$" is doubled so Compose passes the value through.
	if got := svc.Environment["DEVSTACK_KEY_ANTHROPIC_API_KEY"]; got != strings.ReplaceAll(secretKey, "$", "$$") {
		t.Errorf("DEVSTACK_KEY_ANTHROPIC_API_KEY = %q", got)
	}
	for name, value := range map[string]string{"config": svc.Environment[catalog.LiteLLMConfigEnv], "labels": mustJSON(t, svc.Labels)} {
		if strings.Contains(value, "the-secret-value") {
			t.Errorf("the key value is in the %s: %s", name, value)
		}
	}
	if svc.Labels[settingsLabel] == "" {
		t.Error("no settings label to check")
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestDefinitionPassesOneVariableForEntriesThatShareAKeyVariable(t *testing.T) {
	withEnv(t, map[string]string{"ANTHROPIC_API_KEY": "k"})
	other := claude
	other.Name = "claude-2"
	env := definition(t, "p", litellmWith(t, claude, other)).Services["litellm"].Environment
	n := 0
	for k := range env {
		if strings.HasPrefix(k, "DEVSTACK_KEY_") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d key variables in %v, want 1", n, env)
	}
}

func TestDefinitionDoesNotFailForAnUnsetKeyVariable(t *testing.T) {
	withEnv(t, nil)
	env := definition(t, "p", litellmWith(t, claude)).Services["litellm"].Environment
	if _, ok := env["DEVSTACK_KEY_ANTHROPIC_API_KEY"]; ok {
		t.Errorf("an unset variable is passed on: %v", env)
	}
}

func TestUpFailsBeforeStartingAnythingNamingTheUnsetKeyVariableAndTheEntry(t *testing.T) {
	for name, vars := range map[string]map[string]string{"unset": nil, "empty": {"ANTHROPIC_API_KEY": ""}} {
		t.Run(name, func(t *testing.T) {
			withEnv(t, vars)
			f := &fakeDocker{snapshots: [][]Container{nil, healthy("litellm")}}
			_, err := up(t, f, time.Second, litellmWith(t, claude))
			if err == nil {
				t.Fatal("up succeeded")
			}
			for _, want := range []string{"ANTHROPIC_API_KEY", `"claude"`, "export", "devstack up"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q lacks %q", err, want)
				}
			}
			if f.upCalls() != 0 || f.callsWith("pull") != 0 {
				t.Errorf("up started something before failing: %v", f.calls)
			}
		})
	}
}

func TestUpChecksTheKeyVariablesBeforeStartingAnyServiceOfTheStack(t *testing.T) {
	withEnv(t, nil)
	f := &fakeDocker{snapshots: [][]Container{nil, healthy("litellm", "redis")}}
	if _, err := up(t, f, time.Second, resolved(t, "redis", nil), litellmWith(t, claude)); err == nil || f.upCalls() != 0 {
		t.Errorf("err = %v, compose ups = %d; want a failure before anything starts", err, f.upCalls())
	}
}

func TestUpLeavesARunningLiteLLMAloneAndDoesNotCheckItsKeyVariables(t *testing.T) {
	withEnv(t, nil)
	f := &fakeDocker{snapshots: [][]Container{healthy("litellm")}}
	if _, err := up(t, f, time.Second, litellmWith(t, claude)); err != nil {
		t.Errorf("err = %v, want none for a litellm that already exists", err)
	}
}

func TestUpDoesNotNoteNoModelsForAModelList(t *testing.T) {
	withEnv(t, nil)
	f := &fakeDocker{snapshots: [][]Container{nil, healthy("litellm")}}
	progress, err := up(t, f, time.Second, litellmWith(t, lmstd))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(progress, "no models") {
		t.Errorf("progress = %q", progress)
	}
}

func TestUpNeverPrintsTheKeyValue(t *testing.T) {
	withEnv(t, map[string]string{"ANTHROPIC_API_KEY": secretKey})
	f := &fakeDocker{snapshots: [][]Container{nil, healthy("litellm")}}
	progress, err := up(t, f, time.Second, litellmWith(t, claude))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(progress, "the-secret-value") {
		t.Errorf("progress holds the key value:\n%s", progress)
	}
}

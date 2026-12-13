package cli

import (
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/config"
)

const modelListFile = `services:
  litellm:
    model_list:
      - name: claude
        model: anthropic/claude-sonnet-5-5
        api_key_env: ANTHROPIC_API_KEY
      - name: local-lmstudio
        model: openai/qwen3
        api_base: http://host.docker.internal:1234/v1
`

const secretValue = "sk-ant-the-secret-value"

func TestUpPrintsTheModelListNamesAsRoutedModelsAndStartsLiteLLMWithTheEntries(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", secretValue)
	call := inProject(t, modelListFile)
	code, out, errOut := run("up")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if !strings.Contains(out, "Models: claude, local-lmstudio\n") {
		t.Errorf("up output lacks the model names:\n%s", out)
	}
	if got := litellmOf(t, call).ModelList; len(got) != 2 || got[0].APIKeyEnv != "ANTHROPIC_API_KEY" {
		t.Errorf("litellm.ModelList = %+v", got)
	}
	if strings.Contains(out+errOut, secretValue) {
		t.Errorf("the key value is in the output:\n%s%s", out, errOut)
	}
}

func TestUpListsOllamaRoutesBeforeTheModelListNames(t *testing.T) {
	inProject(t, "services:\n  ollama:\n    models: [qwen3]\n"+strings.TrimPrefix(modelListFile, "services:\n"))
	_, out, _ := run("up")
	if !strings.Contains(out, "Models: ollama/*, qwen3, claude, local-lmstudio\n") {
		t.Errorf("up output lacks the models:\n%s", out)
	}
}

func TestUpRejectsAModelListNameThatCollidesWithTheRunningOllamasModelsBeforeStartingAnything(t *testing.T) {
	call := inProject(t, "services:\n  ollama:\n    models: [claude]\n"+strings.TrimPrefix(modelListFile, "services:\n"))
	withContainers(healthy("ollama"))
	code, _, errOut := run("up", "litellm")
	if code != 1 || !strings.Contains(errOut, `model_list name "claude" is a model of ollama`) {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
	if len(call.names) != 0 {
		t.Errorf("started %v", call.names)
	}
}

func TestUpRejectsAnInvalidModelListBeforeStartingAnything(t *testing.T) {
	call := inProject(t, "services:\n  litellm:\n    model_list: []\n")
	code, _, errOut := run("up")
	if code != 1 || !strings.HasPrefix(errOut, "devstack: ") || !strings.Contains(errOut, "model_list must not be empty") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
	if len(call.names) != 0 {
		t.Errorf("started %v", call.names)
	}
}

func TestStatusAndEnvNeverShowTheKeyValueAndStatusListsTheModelListNames(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", secretValue)
	writeConfig(t, inProjectWithContainers(t, healthy("litellm")), modelListFile)
	_, status, _ := run("status")
	_, env, _ := run("env")
	if !strings.Contains(status, "Models: claude, local-lmstudio\n") {
		t.Errorf("status lacks the model names:\n%s", status)
	}
	if strings.Contains(status+env, secretValue) {
		t.Errorf("the key value is in status or env output:\n%s\n%s", status, env)
	}
}

func TestConfigCreateWritesTheModelListEntriesAndNeverAKeyValue(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", secretValue)
	dir := inProjectWithContainers(t, healthy("litellm"))
	writeConfig(t, dir, modelListFile)
	withRecorded(t, nil)
	if code, _, errOut := run("config", "create", "--force"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	got := readConfig(t, dir)
	want := "services:\n  litellm:\n    model_list:\n" +
		"      - name: claude\n        model: anthropic/claude-sonnet-5-5\n        api_key_env: ANTHROPIC_API_KEY\n" +
		"      - name: local-lmstudio\n        model: openai/qwen3\n        api_base: http://host.docker.internal:1234/v1\n"
	if got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
	// down, then up with that file starts litellm with the same entries.
	f, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	specs, err := config.Resolve(nil, f)
	if err != nil || len(specs) != 1 || len(specs[0].ModelList) != 2 {
		t.Errorf("specs = %+v, %v", specs, err)
	}
}

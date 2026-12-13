package cli

import (
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/stack"
)

func TestUpPrintsTheRoutedModelNamesWhenOllamaIsInTheStack(t *testing.T) {
	inProject(t, "services:\n  ollama:\n    models: [llama3.2, qwen3]\n  litellm:\n")
	code, out, errOut := run("up")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if want := "Models: ollama/*, llama3.2, qwen3\n"; !strings.Contains(out, want) {
		t.Errorf("up output lacks %q:\n%s", want, out)
	}
}

func TestUpPrintsNoModelsForLiteLLMWithoutOllama(t *testing.T) {
	inProject(t, "services:\n  litellm:\n")
	_, out, _ := run("up")
	if !strings.Contains(out, "Models: none\n") {
		t.Errorf("up output lacks %q:\n%s", "Models: none", out)
	}
}

func TestUpDoesNotAskOllamaToPullTheModelsLiteLLMRoutes(t *testing.T) {
	call := inProject(t, "services:\n  ollama:\n    models: [qwen3]\n  litellm:\n")
	if code, _, errOut := run("up"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	for _, sp := range call.specs {
		if sp.Service.Name == "litellm" && len(sp.Values.Models) != 0 {
			t.Errorf("litellm has models to pull: %v", sp.Values.Models)
		}
	}
}

func TestStatusShowsTheModelsLiteLLMRoutesWhenOllamaRuns(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t, healthy("litellm"), healthy("ollama")), "services:\n  ollama:\n    models: [qwen3]\n  litellm:\n")
	_, out, _ := run("status")
	if !strings.Contains(out, "Models: ollama/*, qwen3\n") {
		t.Errorf("status lacks the routed models:\n%s", out)
	}
}

func TestStatusShowsNoModelsWhenOllamaIsStopped(t *testing.T) {
	inProjectWithContainers(t, healthy("litellm"), stack.Container{Service: "ollama", State: "exited"})
	_, out, _ := run("status")
	if !strings.Contains(out, "Models: none\n") {
		t.Errorf("status = %q, want Models: none: a stopped ollama is not in the stack", out)
	}
}

func TestStatusShowsNoModelsWithoutOllama(t *testing.T) {
	inProjectWithContainers(t, healthy("litellm"))
	_, out, _ := run("status")
	if !strings.Contains(out, "Models: none\n") {
		t.Errorf("status = %q", out)
	}
}

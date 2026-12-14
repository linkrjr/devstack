package cli

import (
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/stack"
)

// litellmCreated records how a litellm that exists was created.
func litellmCreated(t *testing.T, st stack.Settings) {
	t.Helper()
	st.Version = "v1.113.4"
	withRecorded(t, map[string]stack.Settings{"litellm": st})
}

func TestStatusShowsNoModelsWhenOllamaJoinedAfterLiteLLMWasCreated(t *testing.T) {
	// devstack up litellm, then devstack up ollama: litellm was created with no routes.
	writeConfig(t, inProjectWithContainers(t, healthy("litellm"), healthy("ollama")), "services:\n  ollama:\n  litellm:\n")
	litellmCreated(t, stack.Settings{})
	_, out, _ := run("status")
	if !strings.Contains(out, "Models: none\n") || strings.Contains(out, "Models: ollama/*") {
		t.Errorf("status = %q, want litellm's Models: none", out)
	}
}

func TestStatusShowsTheModelsLiteLLMWasCreatedWith(t *testing.T) {
	inProjectWithContainers(t, healthy("litellm"))
	litellmCreated(t, stack.Settings{Routed: []string{"ollama/*", "qwen3", "claude"}})
	if _, out, _ := run("status"); !strings.Contains(out, "Models: ollama/*, qwen3, claude\n") {
		t.Errorf("status = %q", out)
	}
}

func TestUpPrintsWhatARunningLiteLLMWasCreatedWithNotTheCurrentStackOrFile(t *testing.T) {
	// The file now has ollama, lgtm, a cache and a model_list, and lgtm runs; litellm predates all of it.
	inProject(t, "services:\n  redis:\n  ollama:\n  lgtm:\n  litellm:\n    cache: true\n    model_list:\n      - {name: claude, model: anthropic/x}\n")
	withContainers(healthy("litellm"), healthy("lgtm"))
	litellmCreated(t, stack.Settings{})
	_, out, _ := run("up")
	if !strings.Contains(out, "Models: none\n") {
		t.Errorf("up output lacks Models: none:\n%s", out)
	}
	for _, line := range []string{"Models: ollama", "Models: claude", "Cache:", "Traces:"} {
		if strings.Contains(out, line) {
			t.Errorf("up output has %q for a litellm created without it:\n%s", line, out)
		}
	}
}

func TestUpPrintsTheCacheTracesAndModelsARunningLiteLLMWasCreatedWith(t *testing.T) {
	inProject(t, "services:\n  litellm:\n")
	withContainers(healthy("litellm"))
	litellmCreated(t, stack.Settings{Cache: true, Traces: true, Routed: []string{"ollama/*", "llama3.2"}})
	_, out, _ := run("up")
	for _, want := range []string{"Models: ollama/*, llama3.2\n", "Cache: responses are cached in Redis\n", "Traces: sent to lgtm\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("up output lacks %q:\n%s", want, out)
		}
	}
}

func TestUpPrintsTheCurrentStackForALiteLLMThisUpCreates(t *testing.T) {
	inProject(t, "services:\n  redis:\n  ollama:\n    models: [qwen3]\n  lgtm:\n  litellm:\n    cache: true\n")
	// A stale record of an earlier litellm must not be used: this up creates the container.
	litellmCreated(t, stack.Settings{})
	_, out, _ := run("up")
	for _, want := range []string{"Models: ollama/*, qwen3\n", "Cache: responses are cached in Redis\n", "Traces: sent to lgtm\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("up output lacks %q:\n%s", want, out)
		}
	}
}

func TestUpTreatsAStoppedLiteLLMContainerAsExistingBecauseUpStartsItAsItWas(t *testing.T) {
	inProject(t, "services:\n  ollama:\n  litellm:\n")
	withContainers(stack.Container{Service: "litellm", State: "exited"})
	litellmCreated(t, stack.Settings{})
	if _, out, _ := run("up"); !strings.Contains(out, "Models: none\n") {
		t.Errorf("up output:\n%s", out)
	}
}

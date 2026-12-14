package cli

import (
	"context"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// litellmOf is the litellm among the specs of a start call.
func litellmOf(t *testing.T, call *startCall) config.Resolved {
	t.Helper()
	for _, sp := range call.specs {
		if sp.Service.Name == "litellm" {
			return sp
		}
	}
	t.Fatal("litellm not started")
	return config.Resolved{}
}

func withContainers(cs ...stack.Container) {
	containers = func(context.Context, string) ([]stack.Container, error) { return cs, nil }
}

func TestUpLiteLLMRoutesToTheContainerOllamaThatIsAlreadyRunningWithTheModelsOfTheConfigFile(t *testing.T) {
	call := inProject(t, "services:\n  ollama:\n    models: [qwen3]\n  litellm:\n")
	withContainers(healthy("ollama"))
	code, out, errOut := run("up", "litellm")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got := litellmOf(t, call).Ollama; got == nil || got.Host || got.Service.Name != "ollama" || strings.Join(got.Values.Models, ",") != "qwen3" {
		t.Errorf("litellm.Ollama = %+v, want the running container Ollama with models [qwen3]", got)
	}
	if len(call.specs) != 1 {
		t.Errorf("started %v, want only litellm: the running Ollama is not started or pulled again", call.names)
	}
	if !strings.Contains(out, "Models: ollama/*, qwen3\n") {
		t.Errorf("up output lacks the routed models:\n%s", out)
	}
}

func TestUpLiteLLMRoutesToTheRunningOllamaWithTheDefaultModelsWhenTheConfigFileHasNone(t *testing.T) {
	call := inProject(t, "")
	withContainers(healthy("ollama"))
	if code, _, errOut := run("up", "litellm"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got := litellmOf(t, call).Ollama; got == nil || strings.Join(got.Values.Models, ",") != "llama3.2" {
		t.Errorf("litellm.Ollama = %+v, want the default models", got)
	}
}

func TestUpLiteLLMIgnoresAnOllamaContainerThatIsStopped(t *testing.T) {
	call := inProject(t, "")
	withContainers(stack.Container{Service: "ollama", State: "exited"})
	if code, _, errOut := run("up", "litellm"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got := litellmOf(t, call).Ollama; got != nil {
		t.Errorf("litellm.Ollama = %+v, want none", got)
	}
}

func TestUpLiteLLMRoutesToTheHostOllamaWhenTheConfigFileRunsItOnTheHostAndItAnswers(t *testing.T) {
	call := inProject(t, "services:\n  ollama:\n    host: true\n    ports:\n      api: 11500\n  litellm:\n")
	hostOllamaReachable = func(_ context.Context, port int) bool { return port == 11500 }
	t.Cleanup(func() { hostOllamaReachable = stack.HostOllamaReachable })
	if code, _, errOut := run("up", "litellm"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got := litellmOf(t, call).Ollama; got == nil || !got.Host || got.Values.Port["api"] != 11500 {
		t.Errorf("litellm.Ollama = %+v, want the host Ollama on port 11500", got)
	}
}

func TestUpLiteLLMIgnoresAHostOllamaThatDoesNotAnswer(t *testing.T) {
	call := inProject(t, "services:\n  ollama:\n    host: true\n  litellm:\n")
	hostOllamaReachable = func(context.Context, int) bool { return false }
	t.Cleanup(func() { hostOllamaReachable = stack.HostOllamaReachable })
	if code, _, errOut := run("up", "litellm"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got := litellmOf(t, call).Ollama; got != nil {
		t.Errorf("litellm.Ollama = %+v, want none", got)
	}
}

func TestUpLiteLLMWithOllamaBeingStartedDoesNotLookForARunningOne(t *testing.T) {
	call := inProject(t, "")
	withContainers(healthy("ollama"))
	if code, _, errOut := run("up", "litellm", "ollama"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got := litellmOf(t, call).Ollama; got != nil {
		t.Errorf("litellm.Ollama = %+v, want none: ollama is among the services being started", got)
	}
}

func TestUpWithoutLiteLLMStartsNoOllamaLookup(t *testing.T) {
	call := inProject(t, "")
	withContainers(healthy("ollama"))
	if code, _, errOut := run("up", "redis"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if len(call.specs) != 1 || call.specs[0].Ollama != nil {
		t.Errorf("specs = %+v", call.specs)
	}
}

func TestStatusShowsNoModelsForAHostOllamaThatDoesNotAnswer(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t, healthy("litellm")), "services:\n  ollama:\n    host: true\n  litellm:\n")
	hostOllamaReachable = func(context.Context, int) bool { return false }
	t.Cleanup(func() { hostOllamaReachable = stack.HostOllamaReachable })
	if _, out, _ := run("status"); !strings.Contains(out, "Models: none\n") {
		t.Errorf("status = %q, want Models: none", out)
	}
}

func TestStatusShowsTheModelsOfAHostOllamaThatAnswers(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t, healthy("litellm")), "services:\n  ollama:\n    host: true\n    models: [qwen3]\n  litellm:\n")
	hostOllamaReachable = func(context.Context, int) bool { return true }
	t.Cleanup(func() { hostOllamaReachable = stack.HostOllamaReachable })
	if _, out, _ := run("status"); !strings.Contains(out, "Models: ollama/*, qwen3\n") {
		t.Errorf("status = %q", out)
	}
}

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

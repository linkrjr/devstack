package cli

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// withFakeOllama stands in for the project's Ollama: ls lists models, pull
// records what it is asked to pull and fails with pullErr.
func withFakeOllama(t *testing.T, models []stack.Model, pullErr error) *[]string {
	t.Helper()
	var pulled []string
	listModels = func(context.Context, string) ([]stack.Model, error) { return models, nil }
	pullModels = func(_ context.Context, _ string, sp config.Resolved, names []string, progress io.Writer) error {
		if sp.Service.Name != "ollama" {
			t.Errorf("pulled into %q, want ollama", sp.Service.Name)
		}
		pulled = append(pulled, names...)
		return pullErr
	}
	t.Cleanup(func() { listModels, pullModels = realListModels, realPullModels })
	return &pulled
}

func TestOllamaLsPrintsAModelTableWithNameSizeAndModified(t *testing.T) {
	inProjectWithContainers(t, healthy("ollama"))
	withFakeOllama(t, []stack.Model{{Name: "llama3.2:latest", Size: "2.0 GB", Modified: "2 days ago"}}, nil)
	code, out, errOut := run("ollama", "ls")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || len(lines) != 2 || strings.Fields(lines[0])[0] != "NAME" || !strings.Contains(lines[0], "SIZE") || !strings.Contains(lines[0], "MODIFIED") ||
		!strings.Contains(lines[1], "llama3.2:latest") || !strings.Contains(lines[1], "2.0 GB") || !strings.Contains(lines[1], "2 days ago") {
		t.Errorf("code=%d out=%q stderr=%q", code, out, errOut)
	}
}

func TestOllamaLsPrintsNoModelsAndExitsZeroWhenThereAreNone(t *testing.T) {
	inProjectWithContainers(t, healthy("ollama"))
	withFakeOllama(t, nil, nil)
	if code, out, _ := run("ollama", "ls"); code != 0 || out != "no models\n" {
		t.Errorf("code=%d out=%q", code, out)
	}
}

func TestOllamaLsFailsSuggestingUpOllamaWhenThereIsNoOllamaContainer(t *testing.T) {
	inProjectWithContainers(t, healthy("redis"))
	withFakeOllama(t, nil, nil)
	code, out, errOut := run("ollama", "ls")
	if code == 0 || out != "" || !strings.Contains(errOut, "devstack:") || !strings.Contains(errOut, "devstack up ollama") {
		t.Errorf("code=%d out=%q stderr=%q", code, out, errOut)
	}
}

func TestOllamaLsFailsSuggestingUpOllamaWhenTheOllamaContainerIsStopped(t *testing.T) {
	inProjectWithContainers(t, stack.Container{Service: "ollama", State: "exited"})
	withFakeOllama(t, nil, nil)
	if code, _, errOut := run("ollama", "ls"); code == 0 || !strings.Contains(errOut, "devstack up ollama") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestOllamaLsFailsWithTheListingErrorWhenOllamaCannotBeListed(t *testing.T) {
	inProjectWithContainers(t, healthy("ollama"))
	withFakeOllama(t, nil, nil)
	listModels = func(context.Context, string) ([]stack.Model, error) { return nil, errors.New("boom") }
	if code, _, errOut := run("ollama", "ls"); code == 0 || !strings.Contains(errOut, "devstack: boom") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestOllamaPullPullsTheNamedModelsInOrderOnceEach(t *testing.T) {
	inProjectWithContainers(t, healthy("ollama"))
	pulled := withFakeOllama(t, nil, nil)
	if code, _, errOut := run("ollama", "pull", "b", "a", "b"); code != 0 || !slices.Equal(*pulled, []string{"b", "a"}) {
		t.Errorf("code=%d pulled=%v stderr=%q", code, *pulled, errOut)
	}
}

func TestOllamaPullFailsSuggestingUpOllamaAndPullsNothingWhenOllamaIsNotRunning(t *testing.T) {
	inProjectWithContainers(t)
	pulled := withFakeOllama(t, nil, nil)
	code, _, errOut := run("ollama", "pull", "m")
	if code == 0 || len(*pulled) != 0 || !strings.Contains(errOut, "devstack:") || !strings.Contains(errOut, "devstack up ollama") {
		t.Errorf("code=%d pulled=%v stderr=%q", code, *pulled, errOut)
	}
}

func TestOllamaPullFailsWithThePullError(t *testing.T) {
	inProjectWithContainers(t, healthy("ollama"))
	withFakeOllama(t, nil, errors.New(`ollama: cannot pull model "nope": file does not exist`))
	if code, _, errOut := run("ollama", "pull", "nope"); code == 0 || !strings.Contains(errOut, `devstack: ollama: cannot pull model "nope": file does not exist`) {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestOllamaPullRejectsInvalidModelNamesBeforePullingAnything(t *testing.T) {
	for _, name := range []string{"", "  ", "-h"} {
		inProjectWithContainers(t, healthy("ollama"))
		pulled := withFakeOllama(t, nil, nil)
		if code, _, errOut := run("ollama", "pull", "ok", name); code == 0 || len(*pulled) != 0 || !strings.Contains(errOut, "devstack:") {
			t.Errorf("name %q: code=%d pulled=%v stderr=%q", name, code, *pulled, errOut)
		}
	}
}

func TestOllamaUsageErrorsNameTheUsage(t *testing.T) {
	inProjectWithContainers(t, healthy("ollama"))
	withFakeOllama(t, nil, nil)
	for _, args := range [][]string{{"ollama"}, {"ollama", "rm"}, {"ollama", "ls", "x"}, {"ollama", "pull"}} {
		if code, _, errOut := run(args...); code == 0 || !strings.Contains(errOut, "usage: devstack ollama") {
			t.Errorf("%v: code=%d stderr=%q", args, code, errOut)
		}
	}
}

func TestOllamaPullIgnoresTheModelsInDevstackYaml(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("ollama"))
	writeConfig(t, dir, "services:\n  ollama:\n    models: [llama3.2]\n")
	pulled := withFakeOllama(t, nil, nil)
	run("ollama", "pull", "other")
	if !slices.Equal(*pulled, []string{"other"}) {
		t.Errorf("pulled %v, want only the named model", *pulled)
	}
}

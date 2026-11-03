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
	listModels = func(context.Context, string, config.Resolved) ([]stack.Model, error) { return models, nil }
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
	listModels = func(context.Context, string, config.Resolved) ([]stack.Model, error) { return nil, errors.New("boom") }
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

// inHostOllamaProject sets up a project with `host: true`, no containers, and a host
// Ollama that answers or not; listed records the specs ls was asked about.
func inHostOllamaProject(t *testing.T, cfg string, answers bool) (pulled *[]string, listed *[]config.Resolved) {
	t.Helper()
	dir := inProjectWithContainers(t)
	writeConfig(t, dir, cfg)
	withHostOllama(t, answers)
	pulled = withFakeOllama(t, []stack.Model{{Name: "m", Size: "1 GB", Modified: "now"}}, nil)
	listed = &[]config.Resolved{}
	listModels = func(_ context.Context, _ string, sp config.Resolved) ([]stack.Model, error) {
		*listed = append(*listed, sp)
		return []stack.Model{{Name: "m", Size: "1 GB", Modified: "now"}}, nil
	}
	return pulled, listed
}

const hostConfig = "services:\n  ollama:\n    host: true\n    ports:\n      api: 12345\n"

func TestOllamaLsListsTheHostOllamaOnItsApiPortWhenTheConfigSaysHostAndNoContainerRuns(t *testing.T) {
	_, listed := inHostOllamaProject(t, hostConfig, true)
	code, out, errOut := run("ollama", "ls")
	if code != 0 || !strings.Contains(out, "m") || len(*listed) != 1 || !(*listed)[0].Host || (*listed)[0].Values.Port["api"] != 12345 {
		t.Errorf("code=%d out=%q stderr=%q listed=%v", code, out, errOut, *listed)
	}
}

func TestOllamaPullPullsIntoTheHostOllamaWhenTheConfigSaysHostAndNoContainerRuns(t *testing.T) {
	pulled, _ := inHostOllamaProject(t, hostConfig, true)
	var target config.Resolved
	pullModels = func(_ context.Context, _ string, sp config.Resolved, names []string, _ io.Writer) error {
		target = sp
		*pulled = append(*pulled, names...)
		return nil
	}
	if code, _, errOut := run("ollama", "pull", "m"); code != 0 || !target.Host || target.Values.Port["api"] != 12345 || !slices.Equal(*pulled, []string{"m"}) {
		t.Errorf("code=%d stderr=%q target.Host=%v pulled=%v", code, errOut, target.Host, *pulled)
	}
}

func TestOllamaLsFailsSuggestingUpOllamaWhenTheHostOllamaDoesNotAnswer(t *testing.T) {
	_, listed := inHostOllamaProject(t, hostConfig, false)
	code, _, errOut := run("ollama", "ls")
	if code == 0 || len(*listed) != 0 || !strings.Contains(errOut, "devstack:") || !strings.Contains(errOut, "devstack up ollama") || !strings.Contains(errOut, "12345") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestOllamaLsPrefersARunningContainerOverHostTrue(t *testing.T) {
	_, listed := inHostOllamaProject(t, hostConfig, true)
	containers = func(context.Context, string) ([]stack.Container, error) {
		return []stack.Container{healthy("ollama")}, nil
	}
	run("ollama", "ls")
	if len(*listed) != 1 || (*listed)[0].Host {
		t.Errorf("listed = %v, want the container target", *listed)
	}
}

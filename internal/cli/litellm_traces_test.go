package cli

import (
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/stack"
)

func TestUpSaysLiteLLMSendsTracesToLGTMWhenLGTMIsBeingStarted(t *testing.T) {
	call := inProject(t, "services:\n  lgtm:\n  litellm:\n")
	_, out, _ := run("up")
	if !litellmOf(t, call).Traces || !strings.Contains(out, "Traces: sent to lgtm\n") {
		t.Errorf("traces %v; output:\n%s", litellmOf(t, call).Traces, out)
	}
}

func TestUpSendsLiteLLMTracesToAnLGTMThatAlreadyRuns(t *testing.T) {
	call := inProject(t, "")
	withContainers(healthy("lgtm"))
	_, out, _ := run("up", "litellm")
	if !litellmOf(t, call).Traces || !strings.Contains(out, "Traces: sent to lgtm\n") {
		t.Errorf("traces %v; output:\n%s", litellmOf(t, call).Traces, out)
	}
}

func TestUpSendsNoTracesWhenLGTMIsAbsentOrStopped(t *testing.T) {
	for name, cs := range map[string][]stack.Container{
		"no lgtm":      nil,
		"lgtm stopped": {{Service: "lgtm", State: "exited"}},
		"only redis":   {healthy("redis")},
	} {
		call := inProject(t, "")
		withContainers(cs...)
		_, out, _ := run("up", "litellm")
		if litellmOf(t, call).Traces || strings.Contains(out, "Traces:") {
			t.Errorf("%s: traces %v; output:\n%s", name, litellmOf(t, call).Traces, out)
		}
	}
}

func TestUpDoesNotGiveTracesToOtherServicesWhenLGTMIsInTheStack(t *testing.T) {
	call := inProject(t, "")
	run("up", "lgtm", "redis")
	for _, sp := range call.specs {
		if sp.Traces {
			t.Errorf("%s has traces", sp.Service.Name)
		}
	}
}

func TestStatusShowsTheTracesLineOfALiteLLMCreatedWithThem(t *testing.T) {
	inProjectWithContainers(t, healthy("litellm"), healthy("lgtm"))
	withRecorded(t, map[string]stack.Settings{"litellm": {Version: "v1.113.4", Traces: true}})
	if _, out, _ := run("status"); !strings.Contains(out, "Traces: sent to lgtm") {
		t.Errorf("status = %q", out)
	}
}

func TestStatusShowsNoTracesLineForALiteLLMCreatedWithoutThemEvenIfLGTMRunsNow(t *testing.T) {
	inProjectWithContainers(t, healthy("litellm"), healthy("lgtm"))
	withRecorded(t, map[string]stack.Settings{"litellm": {Version: "v1.113.4"}})
	if _, out, _ := run("status"); strings.Contains(out, "Traces:") {
		t.Errorf("status = %q: litellm was created without lgtm and sends nothing", out)
	}
}

func TestConfigCreateWritesNoTracesKey(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("litellm"), healthy("lgtm"))
	withRecorded(t, map[string]stack.Settings{"litellm": {Version: "v1.113.4", Traces: true}})
	if code, _, _ := run("config", "create"); code != 0 {
		t.Fatal(code)
	}
	if got, want := readConfig(t, dir), "services:\n  lgtm:\n  litellm:\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

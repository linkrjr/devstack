package stack

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func recordedSettings(t *testing.T, label string) Settings {
	t.Helper()
	var st Settings
	if err := json.Unmarshal([]byte(label), &st); err != nil {
		t.Fatalf("settings label %q: %v", label, err)
	}
	return st
}

func TestDefinitionRecordsTheRoutedModelNamesInLiteLLMsSettingsLabel(t *testing.T) {
	ol := spec(t, "ollama")
	ol.Values.Models = []string{"qwen3"}
	f := definition(t, "p", litellmWith(t, lmstd), ol)
	got := recordedSettings(t, f.Services["litellm"].Labels[settingsLabel]).Routed
	if want := "ollama/*,qwen3,local-lmstudio"; strings.Join(got, ",") != want {
		t.Errorf("routed = %v, want %s", got, want)
	}
}

func TestDefinitionRecordsNoRoutedNamesForALiteLLMThatRoutesNothing(t *testing.T) {
	f := definition(t, "p", spec(t, "litellm"))
	if label := f.Services["litellm"].Labels[settingsLabel]; strings.Contains(label, "routed") {
		t.Errorf("settings label = %q", label)
	}
}

func TestDefinitionRecordsNoRoutedNamesForOtherServices(t *testing.T) {
	f := definition(t, "p", spec(t, "redis"), spec(t, "ollama"))
	for name, svc := range f.Services {
		if strings.Contains(svc.Labels[settingsLabel], "routed") {
			t.Errorf("%s: settings label = %q", name, svc.Labels[settingsLabel])
		}
	}
}

func TestUpDoesNotCheckTheCacheNeedsRedisForALiteLLMThatAlreadyExists(t *testing.T) {
	// The cache is fixed when the container is created, from what it was then.
	f := &fakeDocker{snapshots: [][]Container{healthy("litellm")}}
	if _, err := up(t, f, time.Second, cachingLiteLLM(t)); err != nil {
		t.Errorf("err = %v, want none for a litellm that exists", err)
	}
}

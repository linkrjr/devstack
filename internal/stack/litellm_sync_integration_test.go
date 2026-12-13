//go:build integration

package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

// Run with: go test -tags integration -run LiteLLMSync ./internal/stack
// Needs Docker, the shared proxy's port 80 and network access to the Ollama
// registry for two small models (smollm2:135m and all-minilm).

func TestLiteLLMSyncAddsTheOllamaModelsItLacksAndNeverTouchesTheOthers(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const (
		project = "itest-litellm-sync"
		key     = "sk-devstack"
		chatM   = "smollm2:135m"
		// inModels is in ollama's models, so litellm is created with the exact route
		// "all-minilm"; Ollama lists it as all-minilm:latest, which the sync must not add again.
		inModels = "all-minilm"
		laterM   = "all-minilm:22m"
	)
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	ol := spec(t, "ollama")
	ol.Values.Models = []string{inModels}
	ll := spec(t, "litellm")
	ll.Database = "postgres"
	specs := exposed(project, spec(t, "postgres"), ol, ll)
	ol, ll = specs[1], specs[2]
	upProject(t, s, specs...)

	names := func() []string {
		t.Helper()
		ms, err := s.Models(ctx, ol)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, m := range ms {
			out = append(out, m.Name)
		}
		return out
	}
	sync := func() (string, error) {
		var out bytes.Buffer
		err := s.SyncLiteLLMModels(ctx, ll, ol, names(), &out)
		return out.String(), err
	}
	info := func() map[string]map[string]any {
		t.Helper()
		code, body := liteLLMCall(t, project, http.MethodGet, "/model/info", key, "")
		if code != http.StatusOK {
			t.Fatalf("/model/info: %d %s", code, body)
		}
		var list struct {
			Data []struct {
				Name   string         `json:"model_name"`
				Params map[string]any `json:"litellm_params"`
			}
		}
		if err := json.Unmarshal([]byte(body), &list); err != nil {
			t.Fatal(err)
		}
		out := map[string]map[string]any{}
		for _, m := range list.Data {
			out[m.Name] = m.Params
		}
		return out
	}

	// The bare name is not covered by the wildcard, so only the sync can route it.
	if code, _ := chat(t, project, key, chatM); code == http.StatusOK {
		t.Fatalf("%s is answered before it exists", chatM)
	}
	if err := s.PullModels(ctx, ol, []string{chatM}, io.Discard); err != nil {
		t.Fatal(err)
	}
	out, err := sync()
	if want := "litellm: added model \"" + chatM + "\"\n"; err != nil || out != want {
		t.Fatalf("first sync: %q, %v; want only %q: all-minilm is routed already, not to be added as all-minilm:latest", out, err, want)
	}

	t.Run("a second sync prints nothing", func(t *testing.T) {
		if out, err := sync(); err != nil || out != "" {
			t.Errorf("second sync: %q, %v", out, err)
		}
	})

	t.Run("a model added through the sync answers through its bare name", func(t *testing.T) {
		for _, m := range names() {
			m = strings.TrimSuffix(m, ":latest")
			if _, ok := info()[m]; !ok {
				t.Errorf("model %q is not in litellm after the sync: %v", m, info())
			}
		}
		if code, got := chat(t, project, key, chatM); code != http.StatusOK {
			t.Errorf("chat %s: %d %s", chatM, code, got)
		}
	})

	t.Run("a model pulled later is added alone, and models added by hand are not edited or deleted", func(t *testing.T) {
		hand := `{"model_name":"by-hand","litellm_params":{"model":"openai/x","api_base":"http://host.docker.internal:9/v1","api_key":"k"}}`
		if code, got := liteLLMCall(t, project, http.MethodPost, "/model/new", key, hand); code != http.StatusOK {
			t.Fatalf("add by hand: %d %s", code, got)
		}
		before := info()["by-hand"]
		if err := s.PullModels(ctx, ol, []string{laterM}, io.Discard); err != nil {
			t.Fatal(err)
		}
		out, err := sync()
		if err != nil || !strings.Contains(out, "litellm: added model \""+laterM) || strings.Count(out, "added model") != 1 {
			t.Errorf("sync after the pull: %q, %v; want only %s added", out, err, laterM)
		}
		after := info()
		if after["by-hand"]["api_base"] != before["api_base"] || after["by-hand"]["model"] != before["model"] {
			t.Errorf("a model added by hand changed: %v -> %v", before, after["by-hand"])
		}
	})

	t.Run("points the added routes at the Ollama as it runs at sync time", func(t *testing.T) {
		host := ol
		host.Host, host.Values.Port["api"] = true, 11777
		var out bytes.Buffer
		if err := s.SyncLiteLLMModels(ctx, ll, host, []string{"only-on-the-host"}, &out); err != nil || !strings.Contains(out.String(), "only-on-the-host") {
			t.Fatalf("sync: %q, %v", out.String(), err)
		}
		if got := info()["only-on-the-host"]["api_base"]; got != "http://host.docker.internal:11777" {
			t.Errorf("api_base = %v, want the host Ollama", got)
		}
		if got := info()[laterM]["api_base"]; got != "http://ollama:11434" {
			t.Errorf("api_base of a model synced from the container = %v", got)
		}
	})

	t.Run("fails naming the model, not stopping the containers, when litellm refuses", func(t *testing.T) {
		bad := ll
		bad.Values.Cred = map[string]string{"master_key": "sk-wrong"}
		err := s.SyncLiteLLMModels(ctx, bad, ol, []string{"x"}, io.Discard)
		if err == nil || !strings.Contains(err.Error(), "litellm:") {
			t.Errorf("err = %v", err)
		}
		cs, _ := s.Containers(ctx)
		for _, c := range cs {
			// litellm-db is a one-shot that has finished.
			if c.State != "running" && c.Service != "litellm-db" {
				t.Errorf("container %s is %s after the failed sync", c.Service, c.State)
			}
		}
	})
}

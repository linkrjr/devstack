//go:build integration

package stack

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

// Run with: go test -tags integration -run LiteLLMRoutesOllama ./internal/stack
// Needs Docker, the shared proxy's port 80 and network access to the Ollama
// registry for two small chat models (about 600 MB together).

const (
	firstChatModel = "smollm2:135m"
	laterChatModel = "gemma3:270m"
)

// chat asks the litellm of project for a few tokens from model and returns the
// status and, on success, the answer's text.
func chat(t *testing.T, project, key, model string) (int, string) {
	t.Helper()
	body := fmt.Sprintf(`{"model":%q,"max_tokens":5,"messages":[{"role":"user","content":"Say hi"}]}`, model)
	code, got := liteLLMCall(t, project, http.MethodPost, "/v1/chat/completions", key, body)
	if code != http.StatusOK {
		return code, got
	}
	var res struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal([]byte(got), &res); err != nil || len(res.Choices) != 1 {
		t.Fatalf("chat answer for %s is not a completion: %v\n%s", model, err, got)
	}
	return code, res.Choices[0].Message.Content
}

func TestLiteLLMRoutesOllamaModelsByWildcardAndBareNameIncludingOnesPulledLater(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-litellm-ollama"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	ol := spec(t, "ollama")
	ol.Values.Models = []string{firstChatModel}
	specs := exposed(project, ol, spec(t, "litellm"))
	out := upProject(t, s, specs...)
	if strings.Contains(out, "no models") {
		t.Errorf("up says litellm has no models although ollama is in the stack:\n%s", out)
	}
	const key = "sk-devstack"

	t.Run("answers a chat completion for the bare name of a model in models", func(t *testing.T) {
		if code, got := chat(t, project, key, firstChatModel); code != http.StatusOK {
			t.Errorf("bare name: %d %s", code, got)
		}
	})

	t.Run("answers a chat completion for ollama/<model>", func(t *testing.T) {
		if code, got := chat(t, project, key, "ollama/"+firstChatModel); code != http.StatusOK {
			t.Errorf("ollama/%s: %d %s", firstChatModel, code, got)
		}
	})

	t.Run("answers through ollama/<model> for a model pulled after litellm started, without a restart", func(t *testing.T) {
		before, err := dockerRun("inspect", "--format", "{{.State.StartedAt}}", s.Name+"-litellm-1")
		if err != nil {
			t.Fatal(err)
		}
		if err := s.PullModels(ctx, specs[0], []string{laterChatModel}, io.Discard); err != nil {
			t.Fatal(err)
		}
		if code, got := chat(t, project, key, "ollama/"+laterChatModel); code != http.StatusOK {
			t.Errorf("ollama/%s: %d %s", laterChatModel, code, got)
		}
		after, _ := dockerRun("inspect", "--format", "{{.State.StartedAt}}", s.Name+"-litellm-1")
		if before != after {
			t.Errorf("litellm restarted: started at %q, then %q", before, after)
		}
	})

	t.Run("returns an error naming a model that ollama does not have", func(t *testing.T) {
		code, got := chat(t, project, key, "ollama/devstack-no-such-model")
		if code < 400 || !strings.Contains(got, "devstack-no-such-model") {
			t.Errorf("unknown model: %d %s, want an error naming devstack-no-such-model", code, got)
		}
	})
}

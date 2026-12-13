//go:build integration

package stack

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
)

// Run with: go test -tags integration -run LiteLLMCache ./internal/stack
// Needs Docker and the shared proxy's port 80. The model is a fake
// OpenAI-compatible server run by the test on the host (see fakeOpenAI).

// chatRaw posts a chat completion for content to the litellm of project and
// returns the status and response headers.
func chatRaw(t *testing.T, project, key, model, content string) (int, http.Header) {
	t.Helper()
	body := fmt.Sprintf(`{"model":%q,"messages":[{"role":"user","content":%q}]}`, model, content)
	req, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1/v1/chat/completions", strings.NewReader(body))
	req.Host = catalog.HostName("litellm", project)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := (&http.Client{Timeout: time.Minute, Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, resp.Header
}

func TestLiteLLMCacheAnswersARepeatedRequestFromRedis(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const (
		project = "itest-litellm-cache"
		key     = "sk-devstack"
		keyVar  = "DEVSTACK_ITEST_CACHE_KEY"
	)
	fake := startFakeOpenAI(t)
	t.Setenv(keyVar, "dummy-provider-key")
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	ll := spec(t, "litellm")
	ll.Cache = true
	ll.ModelList = []config.ModelEntry{
		{Name: "fake", Model: "openai/fake-model", APIKeyEnv: keyVar, APIBase: fmt.Sprintf("http://host.docker.internal:%d/v1", fake.port)},
	}
	upProject(t, s, exposed(project, spec(t, "redis"), ll)...)
	seen := func() int {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		n := 0
		for _, p := range fake.paths { // LiteLLM also lists the provider's models once
			if p == "POST /v1/chat/completions" {
				n++
			}
		}
		return n
	}

	// The proxy may still be picking the route up.
	liteLLMCall(t, project, http.MethodGet, "/v1/models", key, "")

	t.Run("calls the provider for the first request", func(t *testing.T) {
		code, _ := chatRaw(t, project, key, "fake", "hello cache")
		if code != http.StatusOK || seen() != 1 {
			t.Fatalf("first request: %d, provider saw %d", code, seen())
		}
	})

	t.Run("answers an identical request from the cache without calling the provider", func(t *testing.T) {
		time.Sleep(2 * time.Second) // LiteLLM writes the cache entry after answering
		code, h := chatRaw(t, project, key, "fake", "hello cache")
		if code != http.StatusOK {
			t.Errorf("repeated request: %d", code)
		}
		if h.Get("x-litellm-cache-key") == "" {
			t.Errorf("the repeated answer has no cache key header: %v", h)
		}
		if seen() != 1 {
			t.Errorf("the provider saw %d requests after repeating one request, want 1", seen())
		}
	})

	t.Run("calls the provider again for a different request", func(t *testing.T) {
		if code, _ := chatRaw(t, project, key, "fake", "something else"); code != http.StatusOK || seen() != 2 {
			t.Errorf("different request: %d, provider saw %d, want 2", code, seen())
		}
	})

	t.Run("keeps the cached answers in the project's redis", func(t *testing.T) {
		got, err := dockerRun("exec", s.Name+"-redis-1", "redis-cli", "dbsize")
		if err != nil || strings.TrimSpace(got) == "0" || strings.TrimSpace(got) == "" {
			t.Errorf("redis dbsize = %q, %v; want the cached answers", got, err)
		}
	})
}

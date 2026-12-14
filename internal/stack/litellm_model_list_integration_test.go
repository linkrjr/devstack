//go:build integration

package stack

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
)

// Run with: go test -tags integration -run LiteLLMModelList ./internal/stack
// Needs Docker and the shared proxy's port 80. The cloud model is a fake
// OpenAI-compatible server run by the test on the host, which containers reach
// at host.docker.internal; no real provider is called.

// fakeOpenAI answers every chat completion and records the Authorization headers it saw.
type fakeOpenAI struct {
	port  int
	mu    sync.Mutex
	auth  []string
	paths []string // "METHOD /path" of every request
}

func startFakeOpenAI(t *testing.T) *fakeOpenAI {
	t.Helper()
	l, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeOpenAI{port: l.Addr().(*net.TCPAddr).Port}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		f.paths = append(f.paths, r.Method+" "+r.URL.Path)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"fake-1","object":"chat.completion","created":1,"model":"fake-model","choices":[{"index":0,"message":{"role":"assistant","content":"hello from the fake provider"},"finish_reason":"stop"}],"usage":{"prompt_tokens":1,"completion_tokens":1,"total_tokens":2}}`)
	})}
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	return f
}

func (f *fakeOpenAI) authorizations() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.auth...)
}

func TestLiteLLMModelListRoutesACloudEntryWithTheKeyFromTheEnvironmentAndKeepsTheValueOutOfLabelsAndConfig(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const (
		project = "itest-litellm-models"
		keyVar  = "DEVSTACK_ITEST_KEY"
		secret  = "sk-itest-secret-value-123"
	)
	fake := startFakeOpenAI(t)
	t.Setenv(keyVar, secret)
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	ll := spec(t, "litellm")
	ll.ModelList = []config.ModelEntry{
		{Name: "fake", Model: "openai/fake-model", APIKeyEnv: keyVar, APIBase: fmt.Sprintf("http://host.docker.internal:%d/v1", fake.port)},
	}
	out := upProject(t, s, exposed(project, ll)...)
	container := s.Name + "-litellm-1"

	t.Run("answers a chat completion for the entry's name through the provider with the key from the environment", func(t *testing.T) {
		code, got := chat(t, project, "sk-devstack", "fake")
		if code != 200 || !strings.Contains(got, "hello from the fake provider") {
			t.Fatalf("chat: %d %s", code, got)
		}
		if auths := fake.authorizations(); len(auths) == 0 || auths[len(auths)-1] != "Bearer "+secret {
			t.Errorf("the provider saw Authorization %q, want Bearer %s", auths, secret)
		}
	})

	t.Run("lists the entry among the models", func(t *testing.T) {
		code, body := liteLLMCall(t, project, http.MethodGet, "/v1/models", "sk-devstack", "")
		if code != 200 || !strings.Contains(body, `"fake"`) {
			t.Errorf("/v1/models = %d %s", code, body)
		}
	})

	t.Run("does not note that litellm has no models", func(t *testing.T) {
		if strings.Contains(out, "no models") {
			t.Errorf("up output:\n%s", out)
		}
	})

	t.Run("keeps the key value out of the labels, the settings and the generated config", func(t *testing.T) {
		labels, err := dockerRun("inspect", "--format", "{{json .Config.Labels}}", container)
		if err != nil || strings.Contains(labels, secret) {
			t.Errorf("labels (%v) hold the key value: %s", err, labels)
		}
		settings, err := s.Settings(ctx)
		if b := fmt.Sprint(settings); err != nil || strings.Contains(b, secret) {
			t.Errorf("settings (%v) hold the key value: %s", err, b)
		}
		cfg, err := dockerRun("exec", container, "cat", "/tmp/devstack-litellm.yaml")
		if err != nil || strings.Contains(cfg, secret) || !strings.Contains(cfg, "os.environ/DEVSTACK_KEY_"+keyVar) {
			t.Errorf("generated config (%v) = %s; want a reference to the variable, not the value", err, cfg)
		}
		env, _ := dockerRun("inspect", "--format", "{{range .Config.Env}}{{println .}}{{end}}", container)
		if !strings.Contains(env, "DEVSTACK_KEY_"+keyVar+"="+secret) {
			t.Errorf("the container does not get the key in its environment")
		}
	})

	t.Run("leaves a running litellm alone and does not check its key variable on a later up", func(t *testing.T) {
		t.Setenv(keyVar, "")
		again := upProject(t, s, exposed(project, ll)...)
		if strings.Contains(again, secret) {
			t.Errorf("up output holds the key value:\n%s", again)
		}
		if code, _ := chat(t, project, "sk-devstack", "fake"); code != 200 {
			t.Errorf("chat after the second up: %d", code)
		}
	})

	t.Run("fails before starting anything when a new litellm needs an unset key variable", func(t *testing.T) {
		const other = "itest-litellm-models-unset"
		t.Setenv(keyVar, "")
		o := Stack{Name: "devstack-" + other, Host: other, run: execDocker}
		t.Cleanup(func() { _ = o.Down(ctx, true, io.Discard, io.Discard) })
		var buf bytes.Buffer
		err := o.Up(ctx, exposed(other, ll), time.Minute, &buf)
		if err == nil || !strings.Contains(err.Error(), keyVar) || !strings.Contains(err.Error(), `"fake"`) {
			t.Fatalf("err = %v, want it to name %s and the entry", err, keyVar)
		}
		if ps, _ := dockerRun("ps", "-a", "-q", "--filter", "label=com.docker.compose.project="+o.Name); strings.TrimSpace(ps) != "" {
			t.Errorf("containers exist after the failed up: %s", ps)
		}
	})
}

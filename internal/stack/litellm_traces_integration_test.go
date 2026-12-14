//go:build integration

package stack

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
)

// Run with: go test -tags integration -run LiteLLMTraces ./internal/stack
// Needs Docker and the shared proxy's port 80. The model is a fake
// OpenAI-compatible server run by the test on the host (see fakeOpenAI).

func TestLiteLLMTracesShowUpInGrafanasTempoWhenLGTMIsInTheStack(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const (
		project = "itest-litellm-traces"
		key     = "sk-devstack"
		keyVar  = "DEVSTACK_ITEST_TRACES_KEY"
	)
	fake := startFakeOpenAI(t)
	t.Setenv(keyVar, "dummy-provider-key")
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	ll := spec(t, "litellm")
	ll.ModelList = []config.ModelEntry{
		{Name: "fake", Model: "openai/fake-model", APIKeyEnv: keyVar, APIBase: fmt.Sprintf("http://host.docker.internal:%d/v1", fake.port)},
	}
	lg := spec(t, "lgtm")
	// Other tests may hold lgtm's default host ports.
	lg.Values.Port["otlp_grpc"], lg.Values.Port["otlp_http"] = 24317, 24318
	upProject(t, s, exposed(project, lg, ll)...)
	g := grafana{t: t, host: "grafana." + project + ".localhost", user: "admin", password: "admin"}
	g.ready()
	liteLLMCall(t, project, http.MethodGet, "/v1/models", key, "")

	if code, _ := chat(t, project, key, "fake"); code != http.StatusOK {
		t.Fatalf("chat through litellm: %d", code)
	}

	began := time.Now()
	for g.queryCount("tempo", `{ resource.service.name = "litellm" }`) == 0 {
		if time.Since(began) > 90*time.Second {
			t.Fatal("Tempo has no trace of service litellm 90s after an LLM call")
		}
		time.Sleep(2 * time.Second)
	}
}

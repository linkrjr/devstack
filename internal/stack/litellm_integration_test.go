//go:build integration

package stack

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/catalog"
)

// Run with: go test -tags integration -run LiteLLM ./internal/stack
// Needs a running Docker and the shared proxy's port 80 (free, or the devstack proxy).
// Only a local Ollama is called, with small models pulled from the Ollama registry
// (needs network access to it); no cloud model.

// liteLLMCall sends a request to the litellm of project through the proxy on
// the loopback address, as its hostname, with key as the bearer token when not
// empty. It returns the status and body.
func liteLLMCall(t *testing.T, project, method, path, key, body string) (int, string) {
	t.Helper()
	var code int
	var got []byte
	// The proxy may still be picking the route up: 404, 502 and 503 are its answers, not litellm's.
	for i := 0; i < 15; i++ {
		req, err := http.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = catalog.HostName("litellm", project)
		req.Header.Set("Content-Type", "application/json")
		if key != "" {
			req.Header.Set("Authorization", "Bearer "+key)
		}
		resp, err := (&http.Client{Timeout: 3 * time.Minute, Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
		if err == nil {
			got, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
			if code = resp.StatusCode; code != http.StatusNotFound && code != http.StatusBadGateway && code != http.StatusServiceUnavailable {
				break
			}
		}
		time.Sleep(time.Second)
	}
	return code, string(got)
}

const chatBody = `{"model":"nothing","messages":[{"role":"user","content":"hi"}]}`

func TestLiteLLMStartsBehindTheProxyWithOnlyTheMasterKeyAcceptedAndKeepsNothingAcrossDown(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-litellm"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	sp := spec(t, "litellm")
	sp.Values.Cred["master_key"] = "sk-itest"
	specs := exposed(project, sp)

	out := upProject(t, s, specs...)

	t.Run("runs one container of the pinned image with no published port and no volume", func(t *testing.T) {
		got, err := dockerRun("ps", "--filter", "label=com.docker.compose.project="+s.Name, "--format", "{{.Image}}|{{.Ports}}|{{.Mounts}}")
		if err != nil {
			t.Fatal(err)
		}
		// The image exposes ports; none is published to the host ("->").
		lines := strings.Split(strings.TrimSpace(got), "\n")
		image, rest, _ := strings.Cut(lines[0], "|")
		ports, mounts, _ := strings.Cut(rest, "|")
		if len(lines) != 1 || image != "ghcr.io/berriai/litellm:v1.113.4" || strings.Contains(ports, "->") || mounts != "" {
			t.Errorf("containers = %q, want one litellm container with no published port and no mounts", got)
		}
	})

	t.Run("says litellm has no models and names both ways to add them", func(t *testing.T) {
		if n := strings.Count(out, "litellm has no models"); n != 1 || !strings.Contains(out, "ollama") || !strings.Contains(out, "model_list") {
			t.Errorf("up output has %d notes or lacks a way to add models:\n%s", n, out)
		}
	})

	t.Run("rejects a request without the master key and accepts one with it", func(t *testing.T) {
		if code, body := liteLLMCall(t, project, http.MethodPost, "/v1/chat/completions", "", chatBody); code != http.StatusUnauthorized {
			t.Errorf("without a key: %d %s, want 401", code, body)
		}
		if code, body := liteLLMCall(t, project, http.MethodPost, "/v1/chat/completions", "sk-devstack", chatBody); code != http.StatusUnauthorized {
			t.Errorf("with the default key while another is set: %d %s, want 401", code, body)
		}
		// Accepted: the request gets as far as the model lookup, which fails as there is none.
		code, body := liteLLMCall(t, project, http.MethodPost, "/v1/chat/completions", "sk-itest", chatBody)
		if code != http.StatusBadRequest || !strings.Contains(body, "nothing") {
			t.Errorf("with the master key: %d %s, want 400 naming the unknown model", code, body)
		}
	})

	t.Run("lists no models", func(t *testing.T) {
		code, body := liteLLMCall(t, project, http.MethodGet, "/v1/models", "sk-itest", "")
		var list struct {
			Data []any `json:"data"`
		}
		if err := json.Unmarshal([]byte(body), &list); code != http.StatusOK || err != nil || len(list.Data) != 0 {
			t.Errorf("/v1/models = %d %s (%v), want 200 and an empty list", code, body, err)
		}
	})

	t.Run("serves the app container that takes the env keys of project compose", func(t *testing.T) {
		env := map[string]string{}
		for _, e := range specs[0].Service.Env {
			v, err := specs[0].Service.RenderInNetwork(e, specs[0].Values)
			if err != nil {
				t.Fatal(err)
			}
			env[e.Key] = v
		}
		if env["OPENAI_BASE_URL"] != "http://litellm."+project+".localhost/v1" {
			t.Fatalf("OPENAI_BASE_URL = %q", env["OPENAI_BASE_URL"])
		}
		got, err := dockerRun("run", "--rm", "--network", s.Network(),
			"-e", "OPENAI_BASE_URL="+env["OPENAI_BASE_URL"], "-e", "OPENAI_API_KEY="+env["OPENAI_API_KEY"],
			busyboxImage, "sh", "-c", `wget -q -O- --header "Authorization: Bearer $OPENAI_API_KEY" "$OPENAI_BASE_URL/models"`)
		if err != nil || !strings.Contains(got, `"object":"list"`) {
			t.Errorf("app container listing models: %v\n%s", err, got)
		}
		got, err = dockerRun("run", "--rm", "--network", s.Network(), busyboxImage, "sh", "-c",
			`wget -q -O- --header "Authorization: Bearer sk-wrong" "`+env["OPENAI_BASE_URL"]+`/models"`)
		if err == nil {
			t.Errorf("app container with a wrong key listed models:\n%s", got)
		}
	})

	t.Run("keeps no volume across down and up", func(t *testing.T) {
		if err := s.Down(ctx, false, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		vols, err := dockerRun("volume", "ls", "-q", "--filter", "label=com.docker.compose.project="+s.Name)
		if err != nil || strings.TrimSpace(vols) != "" {
			t.Errorf("volumes after down = %q (%v), want none", vols, err)
		}
		again := upProject(t, s, exposed(project, sp)...)
		if n := strings.Count(again, "litellm has no models"); n != 1 {
			t.Errorf("the note is printed when litellm is created again: got %d\n%s", n, again)
		}
		if code, _ := liteLLMCall(t, project, http.MethodGet, "/v1/models", "sk-itest", ""); code != http.StatusOK {
			t.Errorf("/v1/models after down and up = %d, want 200", code)
		}
	})

	t.Run("does not repeat the note when litellm already runs", func(t *testing.T) {
		if again := upProject(t, s, exposed(project, sp)...); strings.Contains(again, "no models") {
			t.Errorf("second up repeats the note:\n%s", again)
		}
	})
}

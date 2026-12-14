package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
)

// retryDelay is how long the sync waits before asking again while the proxy
// has not picked up litellm's route yet; swapped in tests.
var retryDelay = time.Second

// liteLLMAPI is the management API of one LiteLLM, dialled at base with host
// as the Host header (see ollamaAPI), authorized with its master key.
type liteLLMAPI struct{ base, host, key string }

// SyncLiteLLMModels adds to the LiteLLM ll (in postgres mode, exposed, its
// credentials set) a model, under its bare name, for each of names, the models
// of the Ollama ollama, that LiteLLM has no model of that exact name for. The
// routes point to the Ollama as it runs now. It prints a line per model added,
// never edits or deletes a model, and stops at the first failure, naming the model.
func (s Stack) SyncLiteLLMModels(ctx context.Context, ll, ollama config.Resolved, names []string, progress io.Writer) error {
	base, host, err := proxyEndpoint(ll.Values.URL["api"])
	if err != nil {
		return fmt.Errorf("litellm: cannot find its API URL in %q", ll.Values.URL["api"])
	}
	api := liteLLMAPI{base: base, host: host, key: ll.Values.Cred["master_key"]}
	return api.syncModels(ctx, ollamaBase(ollama), names, progress)
}

// syncModels is SyncLiteLLMModels once the endpoints are known; apiBase is
// where LiteLLM reaches the Ollama.
func (a liteLLMAPI) syncModels(ctx context.Context, apiBase string, names []string, progress io.Writer) error {
	if len(names) == 0 {
		return nil
	}
	has, err := a.modelNames(ctx)
	if err != nil {
		return fmt.Errorf("litellm: cannot list its models: %w", err)
	}
	for _, listed := range names {
		// Ollama's default tag is not part of the bare name (`models: [llama3.2]`
		// routes as llama3.2, and so does the sync); any other tag is.
		name := strings.TrimSuffix(listed, ":latest")
		if has[name] {
			continue
		}
		body := map[string]any{
			"model_name":     name,
			"litellm_params": map[string]string{"model": "ollama/" + listed, "api_base": apiBase},
		}
		if _, _, err := a.do(ctx, http.MethodPost, "/model/new", body); err != nil {
			return fmt.Errorf("litellm: cannot add model %q: %w", name, err)
		}
		fmt.Fprintf(progress, "litellm: added model %q\n", name)
	}
	return nil
}

// modelNames are the names of every model LiteLLM has, from its config or its
// database.
func (a liteLLMAPI) modelNames(ctx context.Context) (map[string]bool, error) {
	body, _, err := a.do(ctx, http.MethodGet, "/model/info", nil)
	if err != nil {
		return nil, err
	}
	var list struct {
		Data []struct {
			Name string `json:"model_name"`
		}
	}
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, fmt.Errorf("cannot read the model list: %w", err)
	}
	names := map[string]bool{}
	for _, m := range list.Data {
		names[m.Name] = true
	}
	return names, nil
}

// do sends a JSON request and returns the body of a 2xx answer; anything else
// is an error carrying LiteLLM's message. The proxy answers 404 or 5xx until
// it has picked up litellm's route, so those are retried briefly.
func (a liteLLMAPI) do(ctx context.Context, method, path string, body any) ([]byte, int, error) {
	var payload []byte
	if body != nil {
		payload, _ = json.Marshal(body)
	}
	var out []byte
	var status int
	var err error
	for attempt := 0; ; attempt++ {
		out, status, err = a.once(ctx, method, path, payload)
		if err == nil || attempt == 15 || (status != http.StatusNotFound && status < 500 && status != 0) {
			return out, status, err
		}
		select {
		case <-ctx.Done():
			return nil, 0, ctx.Err()
		case <-time.After(retryDelay):
		}
	}
}

func (a liteLLMAPI) once(ctx context.Context, method, path string, payload []byte) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, method, a.base+path, bytes.NewReader(payload))
	if err != nil {
		return nil, 0, err
	}
	req.Host = a.host
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+a.key)
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	if resp.StatusCode/100 != 2 {
		return b, resp.StatusCode, fmt.Errorf("%s %s answered %s: %s", method, path, resp.Status, liteLLMMessage(b))
	}
	return b, resp.StatusCode, nil
}

// liteLLMMessage is the reason in an error answer: its error message, else the body.
func liteLLMMessage(body []byte) string {
	var e struct {
		Error  any `json:"error"`
		Detail any `json:"detail"`
	}
	if json.Unmarshal(body, &e) == nil {
		for _, v := range []any{e.Error, e.Detail} {
			switch v := v.(type) {
			case string:
				return v
			case map[string]any:
				if m, ok := v["message"].(string); ok {
					return m
				}
			}
		}
	}
	return strings.TrimSpace(string(body))
}

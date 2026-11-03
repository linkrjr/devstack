package stack

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
)

// ollamaAPI is the HTTP API of one Ollama server, e.g. http://localhost:11434.
// A container Ollama publishes the same port on the host, so it works for both.
type ollamaAPI struct{ base string }

// hostOllama is the Ollama listening on the host's port.
func hostOllama(port int) ollamaAPI { return ollamaAPI{"http://localhost:" + strconv.Itoa(port)} }

// HostOllamaReachable reports whether an Ollama answers on the host's port.
func HostOllamaReachable(ctx context.Context, port int) bool {
	return hostOllama(port).reachable(ctx) == nil
}

func (o ollamaAPI) do(ctx context.Context, method, path string, body any) (*http.Response, error) {
	var payload io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		payload = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, o.base+path, payload)
	if err != nil {
		return nil, err
	}
	return http.DefaultClient.Do(req)
}

// reachable fails unless the server answers its model list.
func (o ollamaAPI) reachable(ctx context.Context) error {
	resp, err := o.do(ctx, http.MethodGet, "/api/tags", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", o.base, resp.Status)
	}
	return nil
}

// models lists the names of the models the server has downloaded.
func (o ollamaAPI) models(ctx context.Context) ([]string, error) {
	resp, err := o.do(ctx, http.MethodGet, "/api/tags", nil)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s answered %s", o.base, resp.Status)
	}
	var tags struct {
		Models []struct{ Name string }
	}
	if err := json.NewDecoder(resp.Body).Decode(&tags); err != nil {
		return nil, fmt.Errorf("cannot read the models of %s: %w", o.base, err)
	}
	var names []string
	for _, m := range tags.Models {
		names = append(names, m.Name)
	}
	return names, nil
}

// HostOllamaModels lists the models the Ollama on the host's port has.
func HostOllamaModels(ctx context.Context, port int) ([]string, error) {
	return hostOllama(port).models(ctx)
}

// has reports whether the server has the model downloaded.
func (o ollamaAPI) has(ctx context.Context, model string) bool {
	resp, err := o.do(ctx, http.MethodPost, "/api/show", map[string]string{"model": model})
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// pullEvent is one line of the stream /api/pull answers with.
type pullEvent struct {
	Status    string `json:"status"`
	Total     int64  `json:"total"`
	Completed int64  `json:"completed"`
	Error     string `json:"error"`
}

// pull downloads the model, writing live progress to out as carriage-return
// lines like `ollama pull` does. A failure leaves Ollama's message as the last
// line written and in the error.
func (o ollamaAPI) pull(ctx context.Context, model string, out io.Writer) error {
	resp, err := o.do(ctx, http.MethodPost, "/api/pull", map[string]any{"model": model, "stream": true})
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var ev pullEvent
		_ = json.NewDecoder(resp.Body).Decode(&ev)
		if ev.Error == "" {
			ev.Error = resp.Status
		}
		return pullFailed(out, ev.Error)
	}
	done := false
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		var ev pullEvent
		if json.Unmarshal(sc.Bytes(), &ev) != nil {
			continue
		}
		switch {
		case ev.Error != "":
			return pullFailed(out, ev.Error)
		case ev.Total > 0:
			fmt.Fprintf(out, "\r%s %d%%\x1b[K", ev.Status, 100*ev.Completed/ev.Total)
		default:
			fmt.Fprintf(out, "\r%s\x1b[K", ev.Status)
		}
		done = ev.Status == "success"
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := sc.Err(); err != nil {
		return err
	}
	if !done {
		return pullFailed(out, "the download ended before it finished")
	}
	fmt.Fprintln(out)
	return nil
}

func pullFailed(out io.Writer, msg string) error {
	fmt.Fprintf(out, "\n%s", msg)
	return errors.New(msg)
}

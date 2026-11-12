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
	"time"
)

// ollamaAPI is the HTTP API of one Ollama server, e.g. http://localhost:11434.
// host, when set, is sent as the Host header, so the proxy can be dialled on
// loopback without resolving its hostname.
type ollamaAPI struct{ base, host string }

// hostOllama is the Ollama listening on the host's port.
func hostOllama(port int) ollamaAPI { return ollamaAPI{base: "http://localhost:" + strconv.Itoa(port)} }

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
	if o.host != "" {
		req.Host = o.host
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

// Model is one model downloaded into an Ollama, as `ollama list` shows it.
type Model struct{ Name, Size, Modified string }

// models lists the downloaded models, formatted like `ollama list`.
func (o ollamaAPI) models(ctx context.Context) ([]Model, error) {
	resp, err := o.do(ctx, http.MethodGet, "/api/tags", nil)
	if err != nil {
		return nil, fmt.Errorf("cannot list models: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cannot list models: %s answered %s", o.base, resp.Status)
	}
	var tags struct {
		Models []struct {
			Name       string    `json:"name"`
			Size       int64     `json:"size"`
			ModifiedAt time.Time `json:"modified_at"`
		}
	}
	if err := json.NewDecoder(resp.Body).Decode(&tags); err != nil {
		return nil, fmt.Errorf("cannot list models: %w", err)
	}
	var models []Model
	for _, m := range tags.Models {
		models = append(models, Model{m.Name, humanBytes(m.Size), humanAge(time.Since(m.ModifiedAt))})
	}
	return models, nil
}

// humanBytes writes a size in decimal units the way `ollama list` does.
func humanBytes(b int64) string {
	for _, u := range []struct {
		size int64
		name string
	}{{1e12, "TB"}, {1e9, "GB"}, {1e6, "MB"}, {1e3, "KB"}} {
		if b >= u.size {
			if v := float64(b) / float64(u.size); v < 10 {
				return fmt.Sprintf("%.1f %s", v, u.name)
			}
			return fmt.Sprintf("%d %s", b/u.size, u.name)
		}
	}
	return fmt.Sprintf("%d B", b)
}

// humanAge writes an age the way `ollama list` does, e.g. "2 days ago".
func humanAge(d time.Duration) string {
	for _, u := range []struct {
		span time.Duration
		name string
	}{{365 * 24 * time.Hour, "year"}, {30 * 24 * time.Hour, "month"}, {7 * 24 * time.Hour, "week"}, {24 * time.Hour, "day"}, {time.Hour, "hour"}, {time.Minute, "minute"}} {
		n := int(d / u.span)
		switch {
		case n == 1 && u.name == "minute":
			return "About a minute ago"
		case n == 1 && u.name == "hour":
			return "About an hour ago"
		case n == 1:
			return "1 " + u.name + " ago"
		case n > 1:
			return fmt.Sprintf("%d %ss ago", n, u.name)
		}
	}
	return "Less than a minute ago"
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

package stack

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

// fakeOllama serves the parts of Ollama's HTTP API that devstack uses.
// present lists the models /api/show knows; pullLines is streamed by
// /api/pull and pulled records the models pulled.
type fakeOllama struct {
	present   map[string]bool
	pullLines []string
	tags      string // /api/tags answer, `{"models":[]}` when empty
	pulled    []string
	hosts     []string // Host header of each request
}

func (f *fakeOllama) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.hosts = append(f.hosts, r.Host)
	var body struct{ Model string }
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch r.URL.Path {
	case "/api/tags":
		if f.tags == "" {
			f.tags = `{"models":[]}`
		}
		fmt.Fprint(w, f.tags)
	case "/api/show":
		if !f.present[body.Model] {
			http.Error(w, `{"error":"model not found"}`, http.StatusNotFound)
		}
	case "/api/pull":
		f.pulled = append(f.pulled, body.Model)
		for _, l := range f.pullLines {
			fmt.Fprintln(w, l)
		}
	default:
		http.NotFound(w, r)
	}
}

// serveOllama starts f and returns the port it listens on.
func serveOllama(t *testing.T, f *fakeOllama) int {
	t.Helper()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	return port
}

func TestOllamaAPIReachableSucceedsWhenTheServerAnswers(t *testing.T) {
	port := serveOllama(t, &fakeOllama{})
	if err := hostOllama(port).reachable(context.Background()); err != nil {
		t.Error(err)
	}
}

func TestOllamaAPIReachableFailsWhenNothingListens(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	u, _ := url.Parse(srv.URL)
	srv.Close()
	port, _ := strconv.Atoi(u.Port())
	if err := hostOllama(port).reachable(context.Background()); err == nil {
		t.Error("want an error when nothing listens")
	}
}

func TestOllamaAPIHasReportsWhetherTheModelIsDownloaded(t *testing.T) {
	api := hostOllama(serveOllama(t, &fakeOllama{present: map[string]bool{"a": true}}))
	if !api.has(context.Background(), "a") || api.has(context.Background(), "b") {
		t.Error("has(a) must be true and has(b) false")
	}
}

func TestOllamaAPIPullStreamsTheLastErrorAsTheFinalLineAndFails(t *testing.T) {
	f := &fakeOllama{pullLines: []string{`{"status":"pulling manifest"}`, `{"error":"pull model manifest: file does not exist"}`}}
	var out strings.Builder
	err := hostOllama(serveOllama(t, f)).pull(context.Background(), "nope", &out)
	if err == nil || !strings.Contains(err.Error(), "file does not exist") {
		t.Fatalf("err = %v, want Ollama's message", err)
	}
	if got := lastLine(out.String(), err); !strings.Contains(got, "file does not exist") {
		t.Errorf("last output line = %q, want Ollama's message", got)
	}
}

func TestOllamaAPIPullSucceedsWhenTheStreamEndsInSuccess(t *testing.T) {
	f := &fakeOllama{pullLines: []string{`{"status":"downloading","total":100,"completed":50}`, `{"status":"success"}`}}
	var out strings.Builder
	if err := hostOllama(serveOllama(t, f)).pull(context.Background(), "m", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "50%") {
		t.Errorf("progress %q is missing the download percentage", out.String())
	}
}

func TestOllamaAPIPullFailsWithOllamasMessageOnAnHTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":"model is required"}`, http.StatusBadRequest)
	}))
	defer srv.Close()
	err := ollamaAPI{base: srv.URL}.pull(context.Background(), "", &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "model is required") {
		t.Errorf("err = %v, want Ollama's message", err)
	}
}

package stack

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
)

// tagsJSON is /api/tags with a model per entry of (name, size in bytes, age).
func tagsJSON(entries ...modelEntry) string {
	var parts []string
	for _, e := range entries {
		parts = append(parts, fmt.Sprintf(`{"name":%q,"size":%d,"modified_at":%q}`, e.name, e.size, time.Now().Add(-e.age).Format(time.RFC3339Nano)))
	}
	return `{"models":[` + strings.Join(parts, ",") + `]}`
}

type modelEntry struct {
	name string
	size int64
	age  time.Duration
}

// exposedOllama is the project's ollama with the proxy on port.
func exposedOllama(t *testing.T, port int) config.Resolved {
	t.Helper()
	specs, err := config.Resolve([]string{"ollama"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	specs[0].Expose("p", port)
	return specs[0]
}

func TestModelsListsNameSizeAndModifiedLikeOllamaListThroughTheProxy(t *testing.T) {
	f := &fakeOllama{tags: tagsJSON(
		modelEntry{"llama3.2:latest", 2019393189, 49 * time.Hour},
		modelEntry{"all-minilm:latest", 45960996, 90 * time.Second},
	)}
	port := serveOllama(t, f)
	got, err := Stack{Name: "p"}.Models(context.Background(), exposedOllama(t, port))
	if err != nil {
		t.Fatal(err)
	}
	want := []Model{
		{"llama3.2:latest", "2.0 GB", "2 days ago"},
		{"all-minilm:latest", "45 MB", "About a minute ago"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("models = %v, want %v", got, want)
	}
	if wantHost := fmt.Sprintf("ollama.p.localhost:%d", port); !slices.Equal(f.hosts, []string{wantHost}) {
		t.Errorf("Host headers = %v, want [%s]", f.hosts, wantHost)
	}
}

func TestModelsIsEmptyWhenTheServerHasNoModels(t *testing.T) {
	port := serveOllama(t, &fakeOllama{})
	got, err := Stack{Name: "p"}.Models(context.Background(), exposedOllama(t, port))
	if err != nil || len(got) != 0 {
		t.Errorf("models = %v, err = %v, want none", got, err)
	}
}

func TestModelsFailsWhenTheOllamaIsNotExposed(t *testing.T) {
	specs, _ := config.Resolve([]string{"ollama"}, nil)
	if _, err := (Stack{Name: "p"}).Models(context.Background(), specs[0]); err == nil {
		t.Error("want an error")
	}
}

func TestHostModelsListsTheModelsOfTheHostOllama(t *testing.T) {
	port := serveOllama(t, &fakeOllama{tags: tagsJSON(modelEntry{"m:latest", 1_500_000_000, 3 * time.Hour})})
	got, err := HostModels(context.Background(), port)
	if want := []Model{{"m:latest", "1.5 GB", "3 hours ago"}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("models = %v, err = %v, want %v", got, err, want)
	}
}

func TestPullModelsPullsOnlyTheRequestedModelsIntoTheSpecsOllama(t *testing.T) {
	var verbs []string
	s := Stack{Name: "p", run: func(_ context.Context, _ string, _ io.Reader, _, _ io.Writer, args ...string) error {
		verbs = append(verbs, strings.Join(args[len(args)-2:], " "))
		return nil
	}}
	sp := resolved(t, "ollama", nil) // its default model, llama3.2, is not requested
	var out strings.Builder
	if err := s.PullModels(context.Background(), sp, []string{"all-minilm"}, &out); err != nil {
		t.Fatal(err)
	}
	if want := []string{"show all-minilm"}; !slices.Equal(verbs, want) {
		t.Errorf("ran %v, want %v", verbs, want)
	}
	if !strings.Contains(out.String(), "all-minilm ready") {
		t.Errorf("output = %q, want a ready line", out.String())
	}
}

package stack

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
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

func TestModelsListsNameSizeAndModifiedLikeOllamaListFromTheContainersPublishedPort(t *testing.T) {
	port := serveOllama(t, &fakeOllama{tags: tagsJSON(
		modelEntry{"llama3.2:latest", 2019393189, 49 * time.Hour},
		modelEntry{"all-minilm:latest", 45960996, 90 * time.Second},
	)})
	var calls []string
	s := Stack{Name: "p", run: func(_ context.Context, _ string, _ io.Reader, stdout, _ io.Writer, args ...string) error {
		calls = append(calls, strings.Join(args, " "))
		_, err := fmt.Fprintf(stdout, "0.0.0.0:%d\n", port)
		return err
	}}
	got, err := s.Models(context.Background())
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
	if len(calls) != 1 || !strings.HasSuffix(calls[0], "port ollama 11434") {
		t.Errorf("ran %q, want one `compose port ollama 11434`", calls)
	}
}

func TestModelsIsEmptyWhenTheServerHasNoModels(t *testing.T) {
	port := serveOllama(t, &fakeOllama{})
	s := Stack{Name: "p", run: func(_ context.Context, _ string, _ io.Reader, stdout, _ io.Writer, _ ...string) error {
		_, err := fmt.Fprintf(stdout, "0.0.0.0:%d\n", port)
		return err
	}}
	got, err := s.Models(context.Background())
	if err != nil || len(got) != 0 {
		t.Errorf("models = %v, err = %v, want none", got, err)
	}
}

func TestModelsReturnsTheComposeError(t *testing.T) {
	boom := errors.New("boom")
	s := Stack{Name: "p", run: func(context.Context, string, io.Reader, io.Writer, io.Writer, ...string) error { return boom }}
	if _, err := s.Models(context.Background()); !errors.Is(err, boom) {
		t.Errorf("err = %v, want %v", err, boom)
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

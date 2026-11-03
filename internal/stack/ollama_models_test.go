package stack

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

const ollamaListOutput = `NAME               ID              SIZE      MODIFIED
llama3.2:latest    a80c4f17acd5    2.0 GB    2 days ago
all-minilm:latest  1b226e2802db    45 MB     About a minute ago
`

func TestModelsParsesNameSizeAndModifiedFromOllamaList(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "p", run: func(_ context.Context, _ string, _ io.Reader, stdout, _ io.Writer, args ...string) error {
		calls = append(calls, args)
		_, err := io.WriteString(stdout, ollamaListOutput)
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
	if cmd := strings.Join(calls[0], " "); !strings.HasSuffix(cmd, "exec -T ollama ollama list") {
		t.Errorf("ran %q, want an exec of `ollama list` in the ollama container", cmd)
	}
}

func TestModelsIsEmptyWhenOllamaListPrintsOnlyTheHeader(t *testing.T) {
	s := Stack{Name: "p", run: func(_ context.Context, _ string, _ io.Reader, stdout, _ io.Writer, _ ...string) error {
		_, err := io.WriteString(stdout, "NAME    ID    SIZE    MODIFIED\n")
		return err
	}}
	got, err := s.Models(context.Background())
	if err != nil || len(got) != 0 {
		t.Errorf("models = %v, err = %v, want none", got, err)
	}
}

func TestModelsReturnsTheExecError(t *testing.T) {
	boom := errors.New("boom")
	s := Stack{Name: "p", run: func(context.Context, string, io.Reader, io.Writer, io.Writer, ...string) error { return boom }}
	if _, err := s.Models(context.Background()); !errors.Is(err, boom) {
		t.Errorf("err = %v, want %v", err, boom)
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

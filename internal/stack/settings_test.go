package stack

import (
	"context"
	"io"
	"reflect"
	"testing"
)

// scripted answers each docker call with the output for its first
// matching argument.
func scripted(calls *[][]string, outputs map[string]string) runner {
	return func(_ context.Context, _ string, _ io.Reader, stdout, _ io.Writer, args ...string) error {
		*calls = append(*calls, args)
		for _, a := range args {
			if out, ok := outputs[a]; ok {
				_, err := io.WriteString(stdout, out)
				return err
			}
		}
		return nil
	}
}

func TestSettingsReadsTheRecordedSettingsOfEachServiceFromItsContainerLabels(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "p", run: scripted(&calls, map[string]string{
		"-q":      "id1\nid2\n",
		"inspect": `{"devstack.service":"postgres","devstack.settings":"{\"version\":\"16\",\"ports\":{\"postgres\":5433},\"credentials\":{\"password\":\"x\"}}"}` + "\n" + `{"com.docker.compose.project":"p"}` + "\n",
	})}
	got, err := s.Settings(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Settings{"postgres": {Version: "16", Ports: map[string]int{"postgres": 5433}, Credentials: map[string]string{"password": "x"}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if want := []string{"inspect", "--format", "{{json .Config.Labels}}", "id1", "id2"}; !reflect.DeepEqual(calls[1], want) {
		t.Errorf("inspect args = %v, want %v", calls[1], want)
	}
}

func TestSettingsIsEmptyWithoutInspectingWhenTheProjectHasNoContainers(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "p", run: scripted(&calls, nil)}
	got, err := s.Settings(context.Background())
	if err != nil || len(got) != 0 || len(calls) != 1 {
		t.Errorf("got %v, %v after %d docker calls; want none after 1", got, err, len(calls))
	}
}

func TestOllamaModelsListsTheNamesTheOllamaContainerHas(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "p", run: scripted(&calls, map[string]string{
		"list": "NAME                ID              SIZE      MODIFIED\nllama3.2:latest     a80c4f17acd5    2.0 GB    2 days ago\nall-minilm:latest   1b226e2802db    45 MB     3 days ago\n",
	})}
	got, err := s.OllamaModels(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"llama3.2:latest", "all-minilm:latest"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if want := []string{"compose", "-p", "p", "exec", "-T", "ollama", "ollama", "list"}; !reflect.DeepEqual(calls[0], want) {
		t.Errorf("args = %v, want %v", calls[0], want)
	}
}

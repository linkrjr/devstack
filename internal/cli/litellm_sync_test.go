package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

type syncCall struct {
	ll, ollama config.Resolved
	names      []string
}

// withSync replaces the call to LiteLLM: it records its arguments and prints
// the line the real one prints for each name. err, when set, is its failure.
func withSync(t *testing.T, err error) *[]syncCall {
	t.Helper()
	var calls []syncCall
	syncLiteLLMModels = func(_ context.Context, _ string, ll, ollama config.Resolved, names []string, progress io.Writer) error {
		calls = append(calls, syncCall{ll, ollama, names})
		for _, n := range names {
			fmt.Fprintf(progress, "litellm: added model %q\n", n)
		}
		return err
	}
	t.Cleanup(func() { syncLiteLLMModels = realSyncLiteLLMModels })
	return &calls
}

// litellmOn records a running litellm started with database db and a master
// key, and Ollama holding models.
func litellmOn(t *testing.T, db string, models ...string) {
	t.Helper()
	withRecorded(t, map[string]stack.Settings{"litellm": {Version: "v1.113.4", Database: db, Credentials: map[string]string{"master_key": "sk-mine"}}}, models...)
}

func TestUpSyncsTheOllamaModelsIntoALiteLLMOnPostgresAfterTheStackIsUp(t *testing.T) {
	inProject(t, "services:\n  ollama:\n  litellm:\n    database: postgres\n")
	withContainers(healthy("litellm"), healthy("ollama"))
	litellmOn(t, "postgres", "llama3.2:latest", "qwen3:4b")
	calls := withSync(t, nil)
	code, out, errOut := run("up")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if len(*calls) != 1 {
		t.Fatalf("sync called %d times, want 1", len(*calls))
	}
	c := (*calls)[0]
	if !slices.Equal(c.names, []string{"llama3.2:latest", "qwen3:4b"}) || c.ollama.Service.Name != "ollama" || c.ollama.Host {
		t.Errorf("sync call = %+v", c)
	}
	if c.ll.Values.Cred["master_key"] != "sk-mine" || c.ll.Values.URL["api"] != "http://litellm."+label(t)+".localhost" {
		t.Errorf("litellm = creds %v, URL %v; want the recorded master key and its proxy URL", c.ll.Values.Cred, c.ll.Values.URL)
	}
	if !strings.Contains(out, `litellm: added model "llama3.2:latest"`) || strings.Index(out, "litellm: added model") > strings.Index(out, "All services are healthy.") {
		t.Errorf("output:\n%s", out)
	}
}

func TestUpSyncsWhetherOrNotThisUpStartedLiteLLMOrOllama(t *testing.T) {
	// Only redis is started; litellm and ollama already run.
	inProject(t, "")
	withContainers(healthy("litellm"), healthy("ollama"), healthy("postgres"))
	litellmOn(t, "postgres", "m")
	calls := withSync(t, nil)
	if code, _, errOut := run("up", "redis"); code != 0 || len(*calls) != 1 {
		t.Errorf("code=%d stderr=%q calls=%d", code, errOut, len(*calls))
	}
}

func TestUpSyncsToTheHostOllamaThatAnswersAndPointsTheRoutesAtIt(t *testing.T) {
	inProject(t, "services:\n  ollama:\n    host: true\n    ports:\n      api: 11500\n  litellm:\n    database: postgres\n")
	withContainers(healthy("litellm"))
	litellmOn(t, "postgres", "m")
	hostOllamaReachable = func(_ context.Context, port int) bool { return port == 11500 }
	t.Cleanup(func() { hostOllamaReachable = stack.HostOllamaReachable })
	calls := withSync(t, nil)
	if code, _, errOut := run("up"); code != 0 || len(*calls) != 1 || !(*calls)[0].ollama.Host || (*calls)[0].ollama.Values.Port["api"] != 11500 {
		t.Errorf("code=%d stderr=%q calls=%+v", code, errOut, *calls)
	}
}

func TestUpSyncsToTheOllamaThatJoinedTheStackAfterLiteLLMWasCreated(t *testing.T) {
	inProject(t, "")
	withContainers(healthy("litellm"), healthy("postgres"))
	litellmOn(t, "postgres", "m")
	calls := withSync(t, nil)
	code, _, errOut := run("up", "ollama")
	if code != 0 || len(*calls) != 1 || (*calls)[0].ollama.Service.Name != "ollama" {
		t.Errorf("code=%d stderr=%q calls = %+v, want one for the ollama of this up", code, errOut, *calls)
	}
}

func TestUpSkipsTheSyncSilentlyWhenNoOllamaIsReachable(t *testing.T) {
	tests := map[string]struct {
		cfg        string
		containers []stack.Container
	}{
		"no ollama in the project":    {"", []stack.Container{healthy("litellm")}},
		"ollama container stopped":    {"", []stack.Container{healthy("litellm"), {Service: "ollama", State: "exited"}}},
		"host ollama does not answer": {"services:\n  ollama:\n    host: true\n", []stack.Container{healthy("litellm")}},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			inProject(t, tt.cfg)
			withContainers(tt.containers...)
			litellmOn(t, "postgres", "m")
			hostOllamaReachable = func(context.Context, int) bool { return false }
			t.Cleanup(func() { hostOllamaReachable = stack.HostOllamaReachable })
			calls := withSync(t, nil)
			code, out, errOut := run("up", "redis")
			if code != 0 || errOut != "" || len(*calls) != 0 || strings.Contains(out, "litellm:") {
				t.Errorf("code=%d stderr=%q calls=%d out=\n%s", code, errOut, len(*calls), out)
			}
		})
	}
}

func TestUpDoesNotSyncWhenLiteLLMIsNotRunningOrHasNoDatabase(t *testing.T) {
	tests := map[string]struct {
		cs []stack.Container
		db string
	}{
		"litellm not in the project":    {[]stack.Container{healthy("ollama")}, "postgres"},
		"litellm stopped":               {[]stack.Container{{Service: "litellm", State: "exited"}, healthy("ollama")}, "postgres"},
		"litellm still starting":        {[]stack.Container{{Service: "litellm", State: "running", Health: "starting"}, healthy("ollama")}, "postgres"},
		"litellm without a database":    {[]stack.Container{healthy("litellm"), healthy("ollama")}, ""},
		"litellm with database none":    {[]stack.Container{healthy("litellm"), healthy("ollama")}, "none"},
		"litellm that recorded nothing": {[]stack.Container{healthy("litellm"), healthy("ollama")}, "unrecorded"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			inProject(t, "")
			withContainers(tt.cs...)
			if tt.db == "unrecorded" {
				withRecorded(t, nil, "m")
			} else {
				litellmOn(t, tt.db, "m")
			}
			calls := withSync(t, nil)
			if code, out, _ := run("up", "redis"); code != 0 || len(*calls) != 0 || strings.Contains(out, "added model") {
				t.Errorf("code=%d calls=%d out=%q", code, len(*calls), out)
			}
		})
	}
}

func TestUpFailsWithTheSyncErrorNamingTheModelButHasStartedTheStack(t *testing.T) {
	call := inProject(t, "services:\n  ollama:\n  litellm:\n    database: postgres\n")
	withContainers(healthy("litellm"), healthy("ollama"))
	litellmOn(t, "postgres", "a", "b")
	withSync(t, errors.New(`litellm: cannot add model "b": POST /model/new answered 400 Bad Request: nope`))
	code, _, errOut := run("up")
	if code != 1 || !strings.HasPrefix(errOut, "devstack: litellm: cannot add model \"b\"") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
	if len(call.names) == 0 {
		t.Error("the stack was not started before the sync")
	}
}

func TestUpFailsNamingOllamaWhenARunningContainerOllamaCannotBeListed(t *testing.T) {
	inProject(t, "")
	withContainers(healthy("litellm"), healthy("ollama"))
	litellmOn(t, "postgres")
	listModels = func(context.Context, string, config.Resolved) ([]stack.Model, error) { return nil, errors.New("boom") }
	calls := withSync(t, nil)
	code, _, errOut := run("up", "redis")
	if code != 1 || !strings.Contains(errOut, "devstack: litellm: cannot list ollama's models: boom") || len(*calls) != 0 {
		t.Errorf("code=%d stderr=%q calls=%d", code, errOut, len(*calls))
	}
}

func TestOllamaPullSyncsTheModelsAfterAllPullsSucceed(t *testing.T) {
	inProjectWithContainers(t, healthy("ollama"), healthy("litellm"))
	var order []string
	pulled := withFakeOllama(t, []stack.Model{{Name: "a:latest"}, {Name: "b:latest"}}, nil)
	pullModels = func(_ context.Context, _ string, _ config.Resolved, names []string, _ io.Writer) error {
		order = append(order, "pull "+strings.Join(names, ","))
		return nil
	}
	litellmOn(t, "postgres", "a:latest", "b:latest")
	calls := withSync(t, nil)
	syncLiteLLMModels = func(_ context.Context, _ string, _, _ config.Resolved, names []string, progress io.Writer) error {
		order = append(order, "sync "+strings.Join(names, ","))
		return nil
	}
	code, _, errOut := run("ollama", "pull", "a", "b")
	if code != 0 || !slices.Equal(order, []string{"pull a,b", "sync a:latest,b:latest"}) || len(*calls) != 0 || len(*pulled) != 0 {
		t.Errorf("code=%d stderr=%q order=%v", code, errOut, order)
	}
}

func TestOllamaPullDoesNotSyncWhenAPullFails(t *testing.T) {
	inProjectWithContainers(t, healthy("ollama"), healthy("litellm"))
	withFakeOllama(t, []stack.Model{{Name: "a"}}, errors.New("pull failed"))
	litellmOn(t, "postgres", "a")
	calls := withSync(t, nil)
	if code, _, _ := run("ollama", "pull", "a"); code != 1 || len(*calls) != 0 {
		t.Errorf("code=%d calls=%d", code, len(*calls))
	}
}

func TestOllamaPullFailsWithTheSyncErrorAfterThePullsSucceeded(t *testing.T) {
	inProjectWithContainers(t, healthy("ollama"), healthy("litellm"))
	pulled := withFakeOllama(t, []stack.Model{{Name: "a"}}, nil)
	litellmOn(t, "postgres", "a")
	withSync(t, errors.New(`litellm: cannot add model "a": boom`))
	code, _, errOut := run("ollama", "pull", "a")
	if code != 1 || !strings.Contains(errOut, `devstack: litellm: cannot add model "a": boom`) || len(*pulled) != 1 {
		t.Errorf("code=%d stderr=%q pulled=%v", code, errOut, *pulled)
	}
}

// pullOutput is what `ollama pull` and `ollama ls` print for the same fake
// Ollama, with cs as the project's containers and recorded as litellm's settings.
func pullAndLs(t *testing.T, recorded func(), cs ...stack.Container) (pull, ls string) {
	t.Helper()
	inProjectWithContainers(t, cs...)
	if recorded != nil {
		recorded() // first: it also stubs the model listing, which the fake Ollama then replaces
	}
	withFakeOllama(t, []stack.Model{{Name: "a:latest", Size: "1 GB", Modified: "now"}}, nil)
	pullModels = func(_ context.Context, _ string, _ config.Resolved, names []string, progress io.Writer) error {
		fmt.Fprintf(progress, "  ollama: pulling %s\n  ollama: %s pulled (1s)\n", names[0], names[0])
		return nil
	}
	calls := withSync(t, nil)
	_, pull, _ = run("ollama", "pull", "a")
	_, ls, _ = run("ollama", "ls")
	if len(*calls) != 0 {
		t.Errorf("the sync ran for %v", cs)
	}
	return pull, ls
}

func TestOllamaPullAndLsPrintExactlyWhatTheyDidWhenLiteLLMIsNotRunningOrHasNoDatabase(t *testing.T) {
	wantPull, wantLs := pullAndLs(t, nil, healthy("ollama"))
	if wantPull != "  ollama: pulling a\n  ollama: a pulled (1s)\n" || !strings.HasPrefix(wantLs, "NAME") {
		t.Fatalf("baseline output changed: %q %q", wantPull, wantLs)
	}
	cases := map[string]struct {
		recorded func()
		cs       []stack.Container
	}{
		"litellm stopped":     {func() { litellmOn(t, "postgres", "a") }, []stack.Container{healthy("ollama"), {Service: "litellm", State: "exited"}}},
		"litellm no database": {func() { litellmOn(t, "", "a") }, []stack.Container{healthy("ollama"), healthy("litellm")}},
		"litellm none":        {func() { litellmOn(t, "none", "a") }, []stack.Container{healthy("ollama"), healthy("litellm")}},
	}
	for name, c := range cases {
		pull, ls := pullAndLs(t, c.recorded, c.cs...)
		if pull != wantPull || ls != wantLs {
			t.Errorf("%s: pull %q, ls %q; want %q, %q", name, pull, ls, wantPull, wantLs)
		}
	}
}

func TestOllamaLsNeverSyncs(t *testing.T) {
	inProjectWithContainers(t, healthy("ollama"), healthy("litellm"))
	withFakeOllama(t, []stack.Model{{Name: "a"}}, nil)
	litellmOn(t, "postgres", "a")
	calls := withSync(t, nil)
	if code, _, _ := run("ollama", "ls"); code != 0 || len(*calls) != 0 {
		t.Errorf("code=%d calls=%d", code, len(*calls))
	}
}

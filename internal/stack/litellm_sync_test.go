package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeLiteLLM is a LiteLLM management API holding the model names it lists.
type fakeLiteLLM struct {
	srv      *httptest.Server
	mu       sync.Mutex
	models   []string
	requests []string // "METHOD path"
	added    []map[string]any
	auth     []string
	hosts    []string
	// failAdd maps a model name to the status /model/new answers for it.
	failAdd map[string]int
	// listFirst answers /model/info with these statuses before it works.
	listFirst []int
}

func newFakeLiteLLM(t *testing.T, models ...string) *fakeLiteLLM {
	t.Helper()
	f := &fakeLiteLLM{models: models, failAdd: map[string]int{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.requests = append(f.requests, r.Method+" "+r.URL.Path)
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		f.hosts = append(f.hosts, r.Host)
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/model/info":
			if len(f.listFirst) > 0 {
				w.WriteHeader(f.listFirst[0])
				f.listFirst = f.listFirst[1:]
				return
			}
			var data []map[string]any
			for _, m := range f.models {
				data = append(data, map[string]any{"model_name": m})
			}
			json.NewEncoder(w).Encode(map[string]any{"data": data})
		case r.Method == http.MethodPost && r.URL.Path == "/model/new":
			var body map[string]any
			json.NewDecoder(r.Body).Decode(&body)
			name, _ := body["model_name"].(string)
			if status := f.failAdd[name]; status != 0 {
				w.WriteHeader(status)
				io.WriteString(w, `{"error":{"message":"boom for `+name+`"}}`)
				return
			}
			f.added = append(f.added, body)
			f.models = append(f.models, name)
			io.WriteString(w, `{"model_id":"x"}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeLiteLLM) api() liteLLMAPI {
	return liteLLMAPI{base: f.srv.URL, host: "litellm.app.localhost", key: "sk-test"}
}

func runSync(t *testing.T, f *fakeLiteLLM, base string, names ...string) (string, error) {
	t.Helper()
	old := retryDelay
	retryDelay = time.Millisecond
	t.Cleanup(func() { retryDelay = old })
	var out bytes.Buffer
	err := f.api().syncModels(context.Background(), base, names, &out)
	return out.String(), err
}

func TestSyncAddsEachOllamaModelLiteLLMLacksUnderItsBareNameAndPrintsALinePerModel(t *testing.T) {
	f := newFakeLiteLLM(t, "other")
	out, err := runSync(t, f, "http://ollama:11434", "llama3.2:latest", "qwen3:4b")
	if err != nil {
		t.Fatal(err)
	}
	if want := "litellm: added model \"llama3.2\"\nlitellm: added model \"qwen3:4b\"\n"; out != want {
		t.Errorf("output = %q, want %q: the default :latest tag is dropped, any other kept", out, want)
	}
	if len(f.added) != 2 {
		t.Fatalf("added = %v", f.added)
	}
	params := f.added[1]["litellm_params"].(map[string]any)
	if f.added[1]["model_name"] != "qwen3:4b" || params["model"] != "ollama/qwen3:4b" || params["api_base"] != "http://ollama:11434" {
		t.Errorf("added = %v", f.added[1])
	}
	// The route names the model as Ollama lists it.
	if got := f.added[0]["litellm_params"].(map[string]any)["model"]; f.added[0]["model_name"] != "llama3.2" || got != "ollama/llama3.2:latest" {
		t.Errorf("added = %v", f.added[0])
	}
}

func TestSyncDropsOnlyTheDefaultLatestTag(t *testing.T) {
	f := newFakeLiteLLM(t)
	runSync(t, f, "http://ollama:11434", "a:latest", "b:8b", "c:latest-extra", "d")
	var got []any
	for _, a := range f.added {
		got = append(got, a["model_name"])
	}
	if want := []any{"a", "b:8b", "c:latest-extra", "d"}; !reflect.DeepEqual(got, want) {
		t.Errorf("names = %v, want %v", got, want)
	}
}

func TestSyncAddsNothingForAModelLiteLLMRoutesUnderItsBareNameFromModels(t *testing.T) {
	// litellm was created with the T2 route "llama3.2" for `models: [llama3.2]`.
	f := newFakeLiteLLM(t, "llama3.2")
	out, err := runSync(t, f, "http://ollama:11434", "llama3.2:latest")
	if err != nil || out != "" || len(f.added) != 0 {
		t.Errorf("out = %q, err = %v, added = %v; want no duplicate llama3.2:latest", out, err, f.added)
	}
}

func TestSyncDoesNotMatchATaggedModelAgainstItsLatestNamedRoute(t *testing.T) {
	f := newFakeLiteLLM(t, "llama3.2:latest")
	if out, _ := runSync(t, f, "http://ollama:11434", "llama3.2:latest"); out == "" {
		t.Error("a route literally named llama3.2:latest is not the bare name llama3.2: the model is added")
	}
}

func TestSyncSendsTheMasterKeyAndTheProxyHostname(t *testing.T) {
	f := newFakeLiteLLM(t)
	if _, err := runSync(t, f, "http://ollama:11434", "a"); err != nil {
		t.Fatal(err)
	}
	for i := range f.requests {
		if f.auth[i] != "Bearer sk-test" || f.hosts[i] != "litellm.app.localhost" {
			t.Errorf("%s: Authorization %q, Host %q", f.requests[i], f.auth[i], f.hosts[i])
		}
	}
}

func TestSyncPrintsNothingAndAddsNothingWhenLiteLLMHasEveryModel(t *testing.T) {
	f := newFakeLiteLLM(t, "a", "b")
	out, err := runSync(t, f, "http://ollama:11434", "a", "b")
	if err != nil || out != "" || len(f.added) != 0 {
		t.Errorf("out = %q, err = %v, added = %v", out, err, f.added)
	}
}

func TestSyncMatchesNamesExactlyAndAddsAModelWhoseNameIsOnlyAPrefixOfAnExistingOne(t *testing.T) {
	f := newFakeLiteLLM(t, "qwen3:4b-extra", "qwen")
	out, err := runSync(t, f, "http://ollama:11434", "qwen3:4b", "qwen3")
	if err != nil || !strings.Contains(out, `"qwen3:4b"`) || !strings.Contains(out, `"qwen3"`) {
		t.Errorf("out = %q, err = %v; want both added", out, err)
	}
}

func TestSyncOnlyListsAndAddsNeverEditsOrDeletes(t *testing.T) {
	f := newFakeLiteLLM(t, "ui-added", "gone-from-ollama", "a")
	if _, err := runSync(t, f, "http://ollama:11434", "a", "b"); err != nil {
		t.Fatal(err)
	}
	for _, r := range f.requests {
		if r != "GET /model/info" && r != "POST /model/new" {
			t.Errorf("request %q: the sync may only list and add models", r)
		}
	}
	if len(f.added) != 1 || f.added[0]["model_name"] != "b" {
		t.Errorf("added = %v, want only b", f.added)
	}
}

func TestSyncAddsNothingAndDoesNotEvenAddWhenOllamaHasNoModels(t *testing.T) {
	f := newFakeLiteLLM(t, "a")
	out, err := runSync(t, f, "http://ollama:11434")
	if err != nil || out != "" || len(f.added) != 0 {
		t.Errorf("out = %q, err = %v", out, err)
	}
}

func TestSyncFailsNamingTheModelAndTheReasonAfterAddingTheEarlierOnes(t *testing.T) {
	f := newFakeLiteLLM(t)
	f.failAdd["b"] = http.StatusBadRequest
	out, err := runSync(t, f, "http://ollama:11434", "a", "b", "c")
	if err == nil {
		t.Fatal("sync succeeded")
	}
	for _, want := range []string{"litellm", `"b"`, "boom for b"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if out != "litellm: added model \"a\"\n" {
		t.Errorf("output = %q, want only the model added before the failure", out)
	}
	if len(f.added) != 1 {
		t.Errorf("added = %v: c must not be tried after b failed", f.added)
	}
}

func TestSyncRetriesAfterTheModelsAddedByAFailedRunAreThere(t *testing.T) {
	f := newFakeLiteLLM(t)
	f.failAdd["b"] = http.StatusInternalServerError
	if _, err := runSync(t, f, "http://ollama:11434", "a", "b"); err == nil {
		t.Fatal("first sync succeeded")
	}
	delete(f.failAdd, "b")
	out, err := runSync(t, f, "http://ollama:11434", "a", "b")
	if err != nil || out != "litellm: added model \"b\"\n" {
		t.Errorf("second sync: %q, %v; want only b added", out, err)
	}
}

func TestSyncFailsNamingLiteLLMWhenItCannotListItsModels(t *testing.T) {
	f := newFakeLiteLLM(t)
	f.srv.Close()
	_, err := runSync(t, f, "http://ollama:11434", "a")
	if err == nil || !strings.Contains(err.Error(), "litellm: cannot list its models") {
		t.Errorf("err = %v", err)
	}
}

func TestSyncRetriesWhileTheProxyHasNotPickedUpTheRouteYet(t *testing.T) {
	f := newFakeLiteLLM(t)
	f.listFirst = []int{http.StatusNotFound, http.StatusBadGateway}
	out, err := runSync(t, f, "http://ollama:11434", "a")
	if err != nil || out != "litellm: added model \"a\"\n" {
		t.Errorf("out = %q, err = %v", out, err)
	}
}

func TestSyncDoesNotRetryAnAnswerFromLiteLLMItself(t *testing.T) {
	f := newFakeLiteLLM(t)
	f.listFirst = []int{http.StatusUnauthorized}
	if _, err := runSync(t, f, "http://ollama:11434", "a"); err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("err = %v, want the 401", err)
	}
	if len(f.requests) != 1 {
		t.Errorf("requests = %v, want one", f.requests)
	}
}

func TestOllamaBaseIsTheNetworkNameForTheContainerAndHostDockerInternalForTheHost(t *testing.T) {
	ol := spec(t, "ollama")
	if got := ollamaBase(ol); got != "http://ollama:11434" {
		t.Errorf("container base = %q", got)
	}
	ol.Host, ol.Values.Port["api"] = true, 11500
	if got := ollamaBase(ol); got != "http://host.docker.internal:11500" {
		t.Errorf("host base = %q", got)
	}
}

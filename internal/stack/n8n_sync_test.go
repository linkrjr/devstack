package stack

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func credentialNames(cs []N8NCredential) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Name+"/"+c.Type)
	}
	return out
}

func byCredentialName(t *testing.T, cs []N8NCredential, name string) N8NCredential {
	t.Helper()
	for _, c := range cs {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no credential %q in %v", name, credentialNames(cs))
	return N8NCredential{}
}

func TestN8NCredentialsAreOneForEachRunningServiceInCatalogOrderNamedAfterIt(t *testing.T) {
	cs := healthy("redis", "postgres", "postgres-reader", "mysql", "mysql-reader", "mongodb", "rabbitmq", "kafka", "mailpit", "ollama", "litellm", "n8n", "vault")
	got := credentialNames(N8NCredentials(cs, nil, "app", 0))
	want := []string{
		"postgres/postgres", "postgres (reader)/postgres", "mysql/mySql", "mysql (reader)/mySql", "mongodb/mongoDb", "redis/redis",
		"rabbitmq/rabbitmq", "mailpit/smtp", "kafka/kafka", "ollama/ollamaApi", "litellm/openAiApi",
	}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("credentials\n got %v\nwant %v", got, want)
	}
}

func TestN8NCredentialsOnlyCoverServicesThatAreRunning(t *testing.T) {
	cs := []Container{{Service: "postgres", State: "running"}, {Service: "redis", State: "exited"}, {Service: "postgres-reader", State: "exited"}}
	if got := credentialNames(N8NCredentials(cs, nil, "app", 0)); strings.Join(got, ",") != "postgres/postgres" {
		t.Errorf("credentials = %v", got)
	}
	if got := N8NCredentials(nil, nil, "app", 0); len(got) != 0 {
		t.Errorf("credentials = %v", got)
	}
}

func TestN8NCredentialsUseTheStackNetworkHostnamesPortsAndDefaultCredentials(t *testing.T) {
	cs := healthy("postgres", "postgres-reader", "mysql", "mongodb", "redis", "rabbitmq", "kafka", "mailpit", "ollama")
	creds := N8NCredentials(cs, nil, "app", 0)
	for name, want := range map[string]map[string]any{
		"postgres":          {"host": "postgres", "port": 5432, "database": "postgres", "user": "postgres", "password": "postgres", "ssl": "disable"},
		"postgres (reader)": {"host": "postgres-reader", "port": 5432, "database": "postgres", "user": "postgres", "password": "postgres"},
		"mysql":             {"host": "mysql", "port": 3306, "database": "devstack", "user": "root", "password": "mysql", "ssl": false},
		"mongodb":           {"host": "mongodb", "port": 27017, "user": "root", "password": "mongo", "configurationType": "values"},
		"redis":             {"host": "redis", "port": 6379, "password": "", "database": 0, "ssl": false},
		"rabbitmq":          {"hostname": "rabbitmq", "port": 5672, "username": "guest", "password": "guest", "vhost": "/", "ssl": false, "passwordless": false},
		"kafka":             {"brokers": "kafka:19092", "clientId": "n8n", "ssl": false, "authentication": false},
		"mailpit":           {"host": "mailpit", "port": 1025, "secure": false, "disableStartTls": true, "user": "", "password": ""},
		"ollama":            {"baseUrl": "http://ollama:11434"},
	} {
		got := byCredentialName(t, creds, name).Data
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s: %s = %#v, want %#v", name, k, got[k], w)
			}
		}
	}
}

func TestN8NCredentialsUseTheConfiguredCredentialsOfTheRunningServices(t *testing.T) {
	settings := map[string]Settings{
		"postgres": {Credentials: map[string]string{"user": "u", "password": "p@ss", "database": "d"}},
		"mysql":    {Credentials: map[string]string{"password": "m", "database": "x"}},
		"mongodb":  {Credentials: map[string]string{"user": "me", "password": "a@b/c"}},
		"litellm":  {Credentials: map[string]string{"master_key": "sk-mine"}},
		"rabbitmq": {Credentials: map[string]string{"user": "r", "password": "q"}},
	}
	creds := N8NCredentials(healthy("postgres", "mysql", "mongodb", "litellm", "rabbitmq"), settings, "app", 0)
	for name, want := range map[string]map[string]any{
		"postgres": {"user": "u", "password": "p@ss", "database": "d"},
		"mysql":    {"user": "root", "password": "m", "database": "x"},
		// n8n puts a MongoDB password into the connection string as it is.
		"mongodb":  {"user": "me", "password": "a%40b%2Fc"},
		"litellm":  {"apiKey": "sk-mine"},
		"rabbitmq": {"username": "r", "password": "q"},
	} {
		got := byCredentialName(t, creds, name).Data
		for k, w := range want {
			if got[k] != w {
				t.Errorf("%s: %s = %#v, want %#v", name, k, got[k], w)
			}
		}
	}
}

func TestN8NCredentialForLiteLLMIsOpenAIOnItsProxyURLWithV1(t *testing.T) {
	c := byCredentialName(t, N8NCredentials(healthy("litellm"), nil, "app", 0), "litellm")
	if c.Type != "openAiApi" || c.Data["url"] != "http://litellm.app.localhost/v1" || c.Data["apiKey"] != "sk-devstack" {
		t.Errorf("litellm = %+v", c)
	}
}

func TestN8NCredentialForTheHostOllamaPointsAtTheHostGateway(t *testing.T) {
	c := byCredentialName(t, N8NCredentials(nil, nil, "app", 11500), "ollama")
	if c.Type != "ollamaApi" || c.Data["baseUrl"] != "http://host.docker.internal:11500" {
		t.Errorf("ollama = %+v", c)
	}
	// The container wins when both are there.
	c = byCredentialName(t, N8NCredentials(healthy("ollama"), nil, "app", 11500), "ollama")
	if c.Data["baseUrl"] != "http://ollama:11434" {
		t.Errorf("ollama = %+v", c)
	}
}

// fakeN8N is an n8n REST API: it logs the owner in, lists the credentials it
// has and takes new ones. failing names a credential it refuses.
type fakeN8N struct {
	mu       sync.Mutex
	has      []map[string]string
	added    []map[string]any
	requests []string
	failing  string
	// workflows are the ones n8n has (id and name); imported are the ones posted.
	workflows []map[string]string
	imported  []map[string]any
	user      string
	password  string
}

func (f *fakeN8N) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	body, _ := io.ReadAll(r.Body)
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/rest/login":
		var in map[string]string
		_ = json.Unmarshal(body, &in)
		if in["emailOrLdapLoginId"] != f.user || in["password"] != f.password {
			http.Error(w, `{"message":"Wrong username or password. Do you have caps lock on?"}`, http.StatusUnauthorized)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "n8n-auth", Value: "ok", Path: "/"})
		_, _ = w.Write([]byte(`{"data":{}}`))
	case r.URL.Path == "/rest/credentials":
		if c, err := r.Cookie("n8n-auth"); err != nil || c.Value != "ok" {
			http.Error(w, `{"message":"Unauthorized"}`, http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": f.has})
			return
		}
		var in map[string]any
		_ = json.Unmarshal(body, &in)
		if in["name"] == f.failing {
			http.Error(w, `{"message":"Credential is invalid"}`, http.StatusBadRequest)
			return
		}
		f.added = append(f.added, in)
		_, _ = w.Write([]byte(`{"data":{"id":"1"}}`))
	case r.URL.Path == "/rest/workflows":
		if c, err := r.Cookie("n8n-auth"); err != nil || c.Value != "ok" {
			http.Error(w, `{"message":"Unauthorized"}`, http.StatusUnauthorized)
			return
		}
		if r.Method == http.MethodGet {
			skip, _ := strconv.Atoi(r.URL.Query().Get("skip"))
			take, _ := strconv.Atoi(r.URL.Query().Get("take"))
			page := []map[string]string{}
			for i := skip; i < len(f.workflows) && (take == 0 || i < skip+take); i++ {
				page = append(page, f.workflows[i])
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"count": len(f.workflows), "data": page})
			return
		}
		var in map[string]any
		_ = json.Unmarshal(body, &in)
		if in["name"] == f.failing {
			http.Error(w, `{"message":"Workflow is invalid"}`, http.StatusBadRequest)
			return
		}
		f.imported = append(f.imported, in)
		_, _ = w.Write([]byte(`{"data":{"id":"1"}}`))
	default:
		http.NotFound(w, r)
	}
}

func newFakeN8N(t *testing.T, has ...map[string]string) (*fakeN8N, n8nAPI) {
	t.Helper()
	f := &fakeN8N{has: has, user: "admin@example.com", password: "Devstack-admin1"}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return f, n8nAPI{base: srv.URL, host: "n8n.app.localhost", email: f.user, password: f.password}
}

func TestAddCredentialsLogsInAddsEachCredentialN8NLacksAndPrintsALinePerCredential(t *testing.T) {
	f, api := newFakeN8N(t)
	creds := []N8NCredential{{"postgres", "postgres", map[string]any{"host": "postgres"}}, {"redis", "redis", map[string]any{"host": "redis"}}}
	var out strings.Builder
	if err := api.addCredentials(context.Background(), creds, &out); err != nil {
		t.Fatal(err)
	}
	if want := "n8n: added credential \"postgres\"\nn8n: added credential \"redis\"\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
	if len(f.added) != 2 || f.added[0]["name"] != "postgres" || f.added[0]["type"] != "postgres" || f.added[0]["data"].(map[string]any)["host"] != "postgres" {
		t.Errorf("added = %v", f.added)
	}
}

func TestAddCredentialsAddsOnlyWhenN8NHasNoCredentialOfThatNameAndType(t *testing.T) {
	f, api := newFakeN8N(t,
		map[string]string{"name": "postgres", "type": "postgres"},
		// Same name, other type: it is not the one devstack adds.
		map[string]string{"name": "redis", "type": "httpBasicAuth"},
		// A credential for a service that is not in the stack any more stays.
		map[string]string{"name": "kafka", "type": "kafka"})
	creds := []N8NCredential{{"postgres", "postgres", nil}, {"redis", "redis", nil}}
	var out strings.Builder
	if err := api.addCredentials(context.Background(), creds, &out); err != nil {
		t.Fatal(err)
	}
	if len(f.added) != 1 || f.added[0]["name"] != "redis" || out.String() != "n8n: added credential \"redis\"\n" {
		t.Errorf("added = %v, output %q", f.added, out.String())
	}
	for _, r := range f.requests {
		if strings.HasPrefix(r, "PATCH") || strings.HasPrefix(r, "PUT") || strings.HasPrefix(r, "DELETE") {
			t.Errorf("request %s edits or deletes", r)
		}
	}
}

func TestAddCredentialsPrintsNothingAndAddsNothingWhenN8NHasThemAll(t *testing.T) {
	f, api := newFakeN8N(t, map[string]string{"name": "postgres", "type": "postgres"})
	var out strings.Builder
	if err := api.addCredentials(context.Background(), []N8NCredential{{"postgres", "postgres", nil}}, &out); err != nil || out.String() != "" || len(f.added) != 0 {
		t.Errorf("err=%v output=%q added=%v", err, out.String(), f.added)
	}
}

func TestAddCredentialsDoesNotEvenLogInWithNothingToAdd(t *testing.T) {
	f, api := newFakeN8N(t)
	if err := api.addCredentials(context.Background(), nil, io.Discard); err != nil || len(f.requests) != 0 {
		t.Errorf("err=%v requests=%v", err, f.requests)
	}
}

func TestAddCredentialsFailsNamingTheCredentialAndTheReasonAndStops(t *testing.T) {
	f, api := newFakeN8N(t)
	f.failing = "mysql"
	creds := []N8NCredential{{"postgres", "postgres", nil}, {"mysql", "mySql", nil}, {"redis", "redis", nil}}
	var out strings.Builder
	err := api.addCredentials(context.Background(), creds, &out)
	if err == nil || !strings.Contains(err.Error(), `n8n: cannot add credential "mysql"`) || !strings.Contains(err.Error(), "Credential is invalid") {
		t.Fatalf("err = %v", err)
	}
	if out.String() != "n8n: added credential \"postgres\"\n" || len(f.added) != 1 {
		t.Errorf("output = %q, added = %v", out.String(), f.added)
	}
}

func TestAddCredentialsFailsNamingTheFirstCredentialWhenTheLoginIsRefused(t *testing.T) {
	_, api := newFakeN8N(t)
	api.password = "Other-pass1"
	err := api.addCredentials(context.Background(), []N8NCredential{{"postgres", "postgres", nil}}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), `n8n: cannot add credential "postgres"`) || !strings.Contains(err.Error(), "devstack down") {
		t.Errorf("err = %v", err)
	}
}

func TestN8NAPIRetriesWhileTheProxyHasNotPickedUpTheRoute(t *testing.T) {
	old := retryDelay
	retryDelay = time.Millisecond
	t.Cleanup(func() { retryDelay = old })
	f, api := newFakeN8N(t)
	tries := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tries++; tries <= 2 {
			http.NotFound(w, r)
			return
		}
		f.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	api.base = srv.URL
	if err := api.addCredentials(context.Background(), []N8NCredential{{"redis", "redis", nil}}, io.Discard); err != nil || len(f.added) != 1 {
		t.Errorf("err = %v, added = %v", err, f.added)
	}
}

func TestN8NAPIWaitsOutTheLoginRateLimit(t *testing.T) {
	old := rateLimitDelay
	rateLimitDelay = time.Millisecond
	t.Cleanup(func() { rateLimitDelay = old })
	f, api := newFakeN8N(t)
	tries := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tries++; tries <= 3 {
			http.Error(w, `{"message":"Too many requests, please try again later."}`, http.StatusTooManyRequests)
			return
		}
		f.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	api.base = srv.URL
	if err := api.addCredentials(context.Background(), []N8NCredential{{"redis", "redis", nil}}, io.Discard); err != nil || len(f.added) != 1 {
		t.Errorf("err = %v, added = %v", err, f.added)
	}
}

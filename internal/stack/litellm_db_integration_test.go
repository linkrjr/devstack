//go:build integration

package stack

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Run with: go test -tags integration -run LiteLLMPostgres ./internal/stack
// Needs Docker and the shared proxy's port 80. The first start creates
// LiteLLM's tables, which takes a minute or more.

// uiLogin posts the admin UI's login form of project's litellm and returns
// the status, the Location of the redirect (not followed) and the cookies set.
func uiLogin(t *testing.T, project, user, password string) (int, string, []*http.Cookie) {
	t.Helper()
	form := url.Values{"username": {user}, "password": {password}}
	req, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1/login", strings.NewReader(form.Encode()))
	req.Host = "litellm." + project + ".localhost"
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	client := &http.Client{Timeout: time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, resp.Header.Get("Location"), resp.Cookies()
}

func TestLiteLLMPostgresKeepsModelsAcrossDownAndUpAndAcceptsTheAdminUILogin(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-litellm-pg"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	ll := spec(t, "litellm")
	ll.Database = "postgres"
	ll.Values.Cred["user"], ll.Values.Cred["password"] = "ui-user", "ui-pass"
	specs := exposed(project, spec(t, "postgres"), ll)
	up := func() string {
		t.Helper()
		var out bytes.Buffer
		if err := s.Up(ctx, specs, 8*time.Minute, &out); err != nil {
			t.Fatalf("%v\n%s", err, out.String())
		}
		return out.String()
	}
	const key = "sk-devstack"
	listed := func() string {
		code, body := liteLLMCall(t, project, http.MethodGet, "/v1/models", key, "")
		if code != http.StatusOK {
			t.Fatalf("/v1/models: %d %s", code, body)
		}
		return body
	}
	up()

	t.Run("runs on its own litellm database of the project's postgres", func(t *testing.T) {
		count := func(db string) string {
			got, err := dockerRun("exec", s.Name+"-postgres-1", "psql", "-U", "postgres", "-d", db, "-tAc", `select count(*) from pg_tables where tablename like 'LiteLLM_%'`)
			if err != nil {
				t.Fatalf("psql %s: %v\n%s", db, err, got)
			}
			return strings.TrimSpace(got)
		}
		if n := count("litellm"); n == "0" || n == "" {
			t.Errorf("the litellm database has no LiteLLM tables: %q", n)
		}
		if n := count("postgres"); n != "0" {
			t.Errorf("the postgres database has %s LiteLLM tables, want its own database used", n)
		}
	})

	t.Run("accepts the admin UI login with user and password and refuses a wrong password", func(t *testing.T) {
		code, loc, cookies := uiLogin(t, project, "ui-user", "ui-pass")
		var token bool
		for _, c := range cookies {
			token = token || (c.Name == "token" && c.Value != "")
		}
		if code/100 != 3 || !strings.Contains(loc, "/ui") || !token {
			t.Errorf("login: %d, Location %q, token cookie %v; want a redirect to the UI with a token", code, loc, token)
		}
		if code, loc, cookies := uiLogin(t, project, "ui-user", "wrong"); len(cookies) != 0 || strings.Contains(loc, "/ui") {
			t.Errorf("wrong password: %d, Location %q, cookies %v; want it refused", code, loc, cookies)
		}
		if code, _ := liteLLMCall(t, project, http.MethodGet, "/ui", "", ""); code/100 != 2 && code/100 != 3 {
			t.Errorf("/ui = %d, want the admin UI", code)
		}
	})

	t.Run("keeps a model added through the API across down and up", func(t *testing.T) {
		body := `{"model_name":"added-by-api","litellm_params":{"model":"openai/some-model","api_base":"http://host.docker.internal:9/v1","api_key":"not-used"}}`
		if code, got := liteLLMCall(t, project, http.MethodPost, "/model/new", key, body); code != http.StatusOK {
			t.Fatalf("add model: %d %s", code, got)
		}
		if !strings.Contains(listed(), "added-by-api") {
			t.Fatalf("model not listed right after adding it: %s", listed())
		}
		if err := s.Down(ctx, false, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		up()
		if !strings.Contains(listed(), "added-by-api") {
			t.Errorf("model gone after down and up: %s", listed())
		}
		if code, _, cookies := uiLogin(t, project, "ui-user", "ui-pass"); code/100 != 3 || len(cookies) == 0 {
			t.Errorf("admin UI login after down and up: %d", code)
		}
	})
}

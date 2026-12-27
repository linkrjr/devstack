//go:build integration

package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
)

// n8nLogin posts the owner login to the n8n of project through the proxy on
// port 80 and returns the status code.
func n8nLogin(t *testing.T, project, email, password string) int {
	t.Helper()
	body := `{"emailOrLdapLoginId":"` + email + `","password":"` + password + `"}`
	var err error
	// The proxy may have been recreated a moment ago and not be listening yet.
	for i := 0; i < 20; i++ {
		var resp *http.Response
		req, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1/rest/login", strings.NewReader(body))
		req.Host = "n8n." + project + ".localhost"
		req.Header.Set("Content-Type", "application/json")
		resp, err = (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if err == nil {
			defer resp.Body.Close()
			_, _ = io.Copy(io.Discard, resp.Body)
			if resp.StatusCode != http.StatusNotFound && resp.StatusCode < 500 {
				return resp.StatusCode
			}
		}
		time.Sleep(time.Second)
	}
	t.Fatal(err)
	return 0
}

func TestN8NOwnerLogsInAndTheLoginFollowsTheCredentialsAcrossDownAndUp(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-n8n"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	n8n := spec(t, "n8n")
	up := func(sp config.Resolved) {
		t.Helper()
		var out bytes.Buffer
		sp.Expose(project, 80)
		if err := s.Up(ctx, []config.Resolved{sp}, 5*time.Minute, &out); err != nil {
			t.Fatalf("%v\n%s", err, out.String())
		}
	}
	up(n8n)
	if code := n8nLogin(t, project, "admin@example.com", "Devstack-admin1"); code != http.StatusOK {
		t.Fatalf("default login answered %d", code)
	}

	if err := s.Down(ctx, false, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	changed := spec(t, "n8n")
	changed.Values.Cred["email"], changed.Values.Cred["password"] = "me@example.com", "Secret-pass1"
	up(changed)
	if code := n8nLogin(t, project, "me@example.com", "Secret-pass1"); code != http.StatusOK {
		t.Errorf("new login answered %d", code)
	}
	if code := n8nLogin(t, project, "admin@example.com", "Devstack-admin1"); code == http.StatusOK {
		t.Error("the old login still works")
	}
}

func TestN8NKeepsItsDataInTheN8NDatabaseOnPostgresAcrossDownAndUp(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-n8n-pg"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	specs := func() []config.Resolved {
		n8n := spec(t, "n8n")
		n8n.Database = "postgres"
		return exposed(project, spec(t, "postgres"), n8n)
	}
	upProject(t, s, specs()...)
	if code := n8nLogin(t, project, "admin@example.com", "Devstack-admin1"); code != http.StatusOK {
		t.Fatalf("login answered %d", code)
	}
	var out bytes.Buffer
	query := `select count(*) from information_schema.tables where table_name = 'user'`
	if err := s.Compose(ctx, nil, &out, &out, "exec", "-T", "postgres", "psql", "-U", "postgres", "-d", "n8n", "-tAc", query); err != nil || strings.TrimSpace(out.String()) != "1" {
		t.Errorf("n8n tables in postgres: %q, %v", out.String(), err)
	}
	if err := s.Down(ctx, false, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	upProject(t, s, specs()...)
	if code := n8nLogin(t, project, "admin@example.com", "Devstack-admin1"); code != http.StatusOK {
		t.Errorf("login after down and up answered %d", code)
	}
}

func TestN8NQueueModeRunsWorkersOnPostgresAndRedis(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-n8n-queue"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	n8n := spec(t, "n8n")
	n8n.Database, n8n.Queue, n8n.Workers = "postgres", true, 2
	upProject(t, s, exposed(project, spec(t, "postgres"), spec(t, "redis"), n8n)...)
	if code := n8nLogin(t, project, "admin@example.com", "Devstack-admin1"); code != http.StatusOK {
		t.Errorf("login answered %d", code)
	}
	cs, err := s.Containers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"n8n", "n8n-worker-1", "n8n-worker-2"} {
		var ok bool
		for _, c := range cs {
			ok = ok || (c.Service == name && c.State == "running" && c.Health == "healthy")
		}
		if !ok {
			t.Errorf("%s is not running and healthy: %+v", name, cs)
		}
	}
}

func TestN8NEmailArrivesInMailpitWhenMailpitIsInTheStack(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-n8n-mail"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	upProject(t, s, exposed(project, spec(t, "mailpit"), spec(t, "n8n"))...)
	req, _ := http.NewRequest(http.MethodPost, "http://127.0.0.1/rest/forgot-password", strings.NewReader(`{"email":"admin@example.com"}`))
	req.Host = "n8n." + project + ".localhost"
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("forgot-password answered %d: %s", resp.StatusCode, body)
	}
	for i := 0; i < 20; i++ {
		code, list := viaProxy(t, "mailpit."+project+".localhost", "/api/v1/messages")
		if code == http.StatusOK && strings.Contains(list, "admin@example.com") {
			return
		}
		time.Sleep(time.Second)
	}
	t.Error("no email arrived in Mailpit")
}

// n8nSession logs in to the n8n of project through the proxy on port 80.
func n8nSession(t *testing.T, project string) *n8nClient {
	t.Helper()
	api := n8nAPI{base: "http://127.0.0.1:80", host: "n8n." + project + ".localhost", email: "admin@example.com", password: "Devstack-admin1"}
	c, err := api.login(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestN8NGetsACredentialForEachRunningServiceThatPassesN8NsTest(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-n8n-creds"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	pg, my := spec(t, "postgres"), spec(t, "mysql")
	pg.Replica, my.Replica = true, true
	specs := exposed(project, pg, my, spec(t, "mongodb"), spec(t, "redis"), spec(t, "rabbitmq"), spec(t, "mailpit"), spec(t, "kafka"), spec(t, "n8n"))
	upProject(t, s, specs...)

	cs, err := s.Containers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	creds := N8NCredentials(cs, settings, project, 0)
	var out strings.Builder
	n8n := specs[len(specs)-1]
	if err := s.AddN8NCredentials(ctx, n8n, creds, &out); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"postgres", "postgres (reader)", "mysql", "mysql (reader)", "mongodb", "redis", "rabbitmq", "mailpit", "kafka"} {
		if !strings.Contains(out.String(), `n8n: added credential "`+name+`"`) {
			t.Errorf("no line for %q in:\n%s", name, out.String())
		}
	}
	if again := (&strings.Builder{}); true {
		if err := s.AddN8NCredentials(ctx, n8n, creds, again); err != nil || again.String() != "" {
			t.Errorf("a second run: %v %q", err, again.String())
		}
	}

	testN8NCredentials(t, project)
}

// testN8NCredentials runs n8n's own "Test" on every credential the n8n of project has.
func testN8NCredentials(t *testing.T, project string) {
	t.Helper()
	ctx := context.Background()
	c := n8nSession(t, project)
	body, _, err := c.do(ctx, http.MethodGet, "/rest/credentials", nil)
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		Data []struct{ ID, Name, Type string }
	}
	if err := json.Unmarshal(body, &list); err != nil {
		t.Fatal(err)
	}
	for _, cr := range list.Data {
		body, _, err := c.do(ctx, http.MethodGet, "/rest/credentials/"+cr.ID+"?includeData=true", nil)
		if err != nil {
			t.Fatal(err)
		}
		var one struct{ Data struct{ Data map[string]any } }
		if err := json.Unmarshal(body, &one); err != nil {
			t.Fatal(err)
		}
		res, _, err := c.do(ctx, http.MethodPost, "/rest/credentials/test",
			map[string]any{"credentials": map[string]any{"id": cr.ID, "name": cr.Name, "type": cr.Type, "data": one.Data.Data}})
		t.Logf("%s (%s): %s %v", cr.Name, cr.Type, res, err)
		if err == nil && !strings.Contains(string(res), `"status":"OK"`) && !strings.Contains(string(res), "no test") {
			t.Errorf("%s: test answered %s", cr.Name, res)
		}
	}
}

func TestN8NCredentialsForOllamaAndLiteLLMPassN8NsTest(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-n8n-ai"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	ollama := spec(t, "ollama")
	ollama.Values.Models = nil
	specs := exposed(project, ollama, spec(t, "litellm"), spec(t, "n8n"))
	upProject(t, s, specs...)
	cs, err := s.Containers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	settings, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := s.AddN8NCredentials(ctx, specs[len(specs)-1], N8NCredentials(cs, settings, project, 0), &out); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ollama", "litellm"} {
		if !strings.Contains(out.String(), `n8n: added credential "`+name+`"`) {
			t.Errorf("no line for %q in:\n%s", name, out.String())
		}
	}
	testN8NCredentials(t, project)
}

const itestWebhookWorkflow = `{"id":"abc123","name":"Daily report","active":true,"connections":{},"settings":{"executionOrder":"v1"},
"nodes":[{"parameters":{"path":"hello","httpMethod":"GET","responseMode":"onReceived"},"id":"11111111-1111-1111-1111-111111111111","name":"Webhook","type":"n8n-nodes-base.webhook","typeVersion":2,"position":[0,0],"webhookId":"22222222-2222-2222-2222-222222222222"}]}`

func TestN8NImportsWorkflowsInactiveAndAQueueWorkerRunsAWebhookOfOne(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-n8n-flows"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	dir := workflowFolder(t, map[string]string{"a.json": itestWebhookWorkflow, "b.json": reportNoID, "bad.json": "{nope"})
	n8n := spec(t, "n8n")
	n8n.Database, n8n.Queue, n8n.Workers, n8n.Workflows = "postgres", true, 1, dir
	specs := exposed(project, spec(t, "postgres"), spec(t, "redis"), n8n)
	upProject(t, s, specs...)

	var out strings.Builder
	err := s.ImportN8NWorkflows(ctx, specs[len(specs)-1], &out)
	if err == nil || !strings.Contains(err.Error(), "bad.json") {
		t.Errorf("err = %v, want one naming bad.json", err)
	}
	if want := "n8n: imported workflow \"Daily report\"\nn8n: imported workflow \"Weekly report\"\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
	var again strings.Builder
	_ = s.ImportN8NWorkflows(ctx, specs[len(specs)-1], &again)
	if again.String() != "" {
		t.Errorf("a second import printed %q", again.String())
	}

	c := n8nSession(t, project)
	body, _, err := c.do(ctx, http.MethodGet, "/rest/workflows/abc123", nil)
	if err != nil {
		t.Fatal(err)
	}
	var wf struct {
		Data struct {
			Active    bool
			VersionID string `json:"versionId"`
		}
	}
	if err := json.Unmarshal(body, &wf); err != nil || wf.Data.Active {
		t.Fatalf("workflow %s: active=%v err=%v", body, wf.Data.Active, err)
	}
	if _, _, err := c.do(ctx, http.MethodPost, "/rest/workflows/abc123/activate", map[string]any{"versionId": wf.Data.VersionID}); err != nil {
		t.Fatal(err)
	}
	var code int
	var resp string
	for i := 0; i < 20; i++ {
		if code, resp = viaProxy(t, "n8n."+project+".localhost", "/webhook/hello"); code == http.StatusOK {
			break
		}
		time.Sleep(time.Second)
	}
	if code != http.StatusOK {
		t.Fatalf("webhook answered %d %s", code, resp)
	}
	// In queue mode only a worker runs an execution, so one that succeeded ran on it.
	var status string
	for i := 0; i < 20 && status != "success"; i++ {
		time.Sleep(time.Second)
		body, _, err := c.do(ctx, http.MethodGet, "/rest/executions?limit=5", nil)
		if err != nil {
			t.Fatal(err)
		}
		var ex struct {
			Data struct {
				Results []struct{ Status, Mode string }
			}
		}
		_ = json.Unmarshal(body, &ex)
		status = ""
		for _, r := range ex.Data.Results {
			if r.Mode == "webhook" {
				status = r.Status
			}
		}
	}
	if status != "success" {
		t.Errorf("execution status = %q", status)
	}
}

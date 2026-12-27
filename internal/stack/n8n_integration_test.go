//go:build integration

package stack

import (
	"bytes"
	"context"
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

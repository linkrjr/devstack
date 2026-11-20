//go:build integration

package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
)

// sqlLab logs in to the superset of project through the proxy on port 80 and
// returns a function that runs sql on the connection named name through SQL
// Lab and returns the first value of the first row.
func sqlLab(t *testing.T, project string) (names func() map[string]int, selectOne func(name string) any) {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	c := &supersetClient{
		supersetAPI: supersetAPI{base: "http://127.0.0.1:80", host: "superset." + project + ".localhost", user: "admin", password: "admin"},
		http:        &http.Client{Jar: jar, Timeout: time.Minute},
	}
	if err := c.login(context.Background()); err != nil {
		t.Fatal(err)
	}
	names = func() map[string]int {
		body, _, err := c.do(context.Background(), http.MethodGet, "/api/v1/database/?q=(columns:!(id,database_name),page_size:-1)", nil)
		if err != nil {
			t.Fatal(err)
		}
		var list struct {
			Result []struct {
				ID   int    `json:"id"`
				Name string `json:"database_name"`
			}
		}
		if err := json.Unmarshal(body, &list); err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, d := range list.Result {
			out[d.Name] = d.ID
		}
		return out
	}
	selectOne = func(name string) any {
		t.Helper()
		id, ok := names()[name]
		if !ok {
			t.Fatalf("superset has no connection %q: %v", name, names())
		}
		body, _, err := c.do(context.Background(), http.MethodPost, "/api/v1/sqllab/execute/",
			map[string]any{"database_id": id, "sql": "select 1 as one", "runAsync": false, "queryLimit": 10})
		if err != nil {
			t.Fatalf("select 1 on %q: %v", name, err)
		}
		var res struct {
			Data []map[string]any `json:"data"`
		}
		if err := json.Unmarshal(body, &res); err != nil || len(res.Data) != 1 {
			t.Fatalf("select 1 on %q answered %s", name, body)
		}
		return res.Data[0]["one"]
	}
	return names, selectOne
}

func upProject(t *testing.T, s Stack, specs ...config.Resolved) string {
	t.Helper()
	var out bytes.Buffer
	if err := s.Up(context.Background(), specs, 5*time.Minute, &out); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	return out.String()
}

func exposed(project string, specs ...config.Resolved) []config.Resolved {
	for i := range specs {
		specs[i].Expose(project, 80)
	}
	return specs
}

func TestSupersetListsAConnectionToEachSQLServiceAndItsReaderThatRunSelectOne(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-superset-conns"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	pg, my := spec(t, "postgres"), spec(t, "mysql")
	pg.Replica, my.Replica = true, true
	out := upProject(t, s, exposed(project, pg, my, spec(t, "superset"))...)
	_, selectOne := sqlLab(t, project)
	for _, name := range []string{"postgres", "postgres (reader)", "mysql", "mysql (reader)"} {
		if got := selectOne(name); got != float64(1) {
			t.Errorf("select 1 on %q = %v, want 1", name, got)
		}
		if !strings.Contains(out, `added connection "`+name+`"`) {
			t.Errorf("up output has no line for %q:\n%s", name, out)
		}
	}
	if again := upProject(t, s, exposed(project, pg, my, spec(t, "superset"))...); strings.Contains(again, "added connection") {
		t.Errorf("a second up added connections:\n%s", again)
	}
}

func TestUpAddsThePostgresConnectionWhenPostgresIsStartedAfterSuperset(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-superset-later"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	if out := upProject(t, s, exposed(project, spec(t, "superset"))...); strings.Contains(out, "added connection") {
		t.Errorf("up with no database added a connection:\n%s", out)
	}
	if out := upProject(t, s, exposed(project, spec(t, "postgres"))...); !strings.Contains(out, `added connection "postgres"`) {
		t.Errorf("up postgres did not add the connection:\n%s", out)
	}
	_, selectOne := sqlLab(t, project)
	if got := selectOne("postgres"); got != float64(1) {
		t.Errorf("select 1 on postgres = %v, want 1", got)
	}
}

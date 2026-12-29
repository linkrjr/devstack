//go:build integration

package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
)

// apRequest sends a JSON request to the Activepieces of project through the
// proxy on port 80, with token as the bearer when it is not empty, and returns
// the status and body. The proxy may have been recreated a moment ago and not
// know the route yet, so 404 and 5xx are retried briefly.
func apRequest(t *testing.T, project, method, path, token, body string) (int, []byte) {
	t.Helper()
	var err error
	for i := 0; i < 30; i++ {
		var resp *http.Response
		req, _ := http.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
		req.Host = "activepieces." + project + ".localhost"
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err = (&http.Client{Timeout: 30 * time.Second}).Do(req)
		if err == nil {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if resp.StatusCode != http.StatusNotFound && resp.StatusCode < 500 {
				return resp.StatusCode, b
			}
			err = nil
		}
		time.Sleep(time.Second)
	}
	t.Fatalf("%s %s: %v", method, path, err)
	return 0, nil
}

func apFlag(t *testing.T, project, name string) any {
	t.Helper()
	_, b := apRequest(t, project, http.MethodGet, "/api/v1/flags", "", "")
	var flags map[string]any
	if err := json.Unmarshal(b, &flags); err != nil {
		t.Fatalf("flags: %v\n%s", err, b)
	}
	return flags[name]
}

func TestActivepiecesKeepsItsUsersAndSessionsAcrossDownAndUpAndLosesThemWithVolumes(t *testing.T) { // AC2, AC3, AC11, AC12
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-activepieces"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	specs := func() []config.Resolved { return exposed(project, spec(t, "activepieces")) }
	upProject(t, s, specs()...)

	if got := apFlag(t, project, "PUBLIC_URL"); got != "http://activepieces."+project+".localhost/" {
		t.Errorf("PUBLIC_URL = %v", got)
	}
	if got := apFlag(t, project, "USER_CREATED"); got == true {
		t.Errorf("USER_CREATED on a fresh volume = %v (want it absent or false)", got)
	}
	code, b := apRequest(t, project, http.MethodPost, "/api/v1/authentication/sign-up", "",
		`{"email":"admin@example.com","password":"Devstack-admin1","firstName":"Devstack","lastName":"Admin","trackEvents":false,"newsLetter":false}`)
	if code != http.StatusOK {
		t.Fatalf("sign-up answered %d: %s", code, b)
	}
	var user struct{ Token string }
	if err := json.Unmarshal(b, &user); err != nil || user.Token == "" {
		t.Fatalf("sign-up body: %v\n%s", err, b)
	}

	if err := s.Down(ctx, false, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	upProject(t, s, specs()...)
	if got := apFlag(t, project, "USER_CREATED"); got != true {
		t.Errorf("USER_CREATED after down and up = %v", got)
	}
	// The session of before still works: the JWT secret is fixed.
	if code, b := apRequest(t, project, http.MethodGet, "/api/v1/projects", user.Token, ""); code != http.StatusOK {
		t.Errorf("old token answered %d: %s", code, b)
	}

	if err := s.Down(ctx, true, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	upProject(t, s, specs()...)
	if got := apFlag(t, project, "USER_CREATED"); got == true {
		t.Errorf("USER_CREATED after down --volumes and up = %v", got)
	}
}

func TestActivepiecesAdminIsSignedUpOnceAndAChangedLoginIsOnlyWarnedAbout(t *testing.T) { // AC7, AC8, AC9
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-activepieces-admin"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	ap := exposed(project, spec(t, "activepieces"))[0]
	ap.Values.Cred["email"], ap.Values.Cred["password"] = "me@example.com", "Secret-pass1!"
	upProject(t, s, ap)

	var out strings.Builder
	if ok, err := s.EnsureActivepiecesAdmin(ctx, ap, &out); err != nil || !ok || out.String() != "" {
		t.Fatalf("ok=%v err=%v output=%q", ok, err, out.String())
	}
	signIn := func(email, password string) int {
		code, _ := apRequest(t, project, http.MethodPost, "/api/v1/authentication/sign-in", "", `{"email":"`+email+`","password":"`+password+`"}`)
		return code
	}
	if got := signIn("me@example.com", "Secret-pass1!"); got != http.StatusOK {
		t.Errorf("the configured login answered %d", got)
	}
	if got := signIn("admin@example.com", "Devstack-admin1"); got == http.StatusOK {
		t.Error("the default login signs in")
	}
	// A second run signs in only; a changed password is warned about and nothing is changed.
	if ok, err := s.EnsureActivepiecesAdmin(ctx, ap, &out); err != nil || !ok || out.String() != "" {
		t.Errorf("second run: ok=%v err=%v output=%q", ok, err, out.String())
	}
	ap.Values.Cred["password"] = "Other-pass2!"
	if ok, err := s.EnsureActivepiecesAdmin(ctx, ap, &out); err != nil || ok || !strings.Contains(out.String(), "applies only to a new data volume") {
		t.Errorf("changed login: ok=%v err=%v output=%q", ok, err, out.String())
	}
	if got := signIn("me@example.com", "Secret-pass1!"); got != http.StatusOK {
		t.Errorf("the original login answered %d after the warning", got)
	}
}

func apSignUp(t *testing.T, project string) string {
	t.Helper()
	code, b := apRequest(t, project, http.MethodPost, "/api/v1/authentication/sign-up", "",
		`{"email":"admin@example.com","password":"Devstack-admin1","firstName":"Devstack","lastName":"Admin","trackEvents":false,"newsLetter":false}`)
	if code != http.StatusOK {
		t.Fatalf("sign-up answered %d: %s", code, b)
	}
	var user struct{ Token string }
	if err := json.Unmarshal(b, &user); err != nil || user.Token == "" {
		t.Fatalf("sign-up body: %v\n%s", err, b)
	}
	return user.Token
}

func healthyContainers(t *testing.T, s Stack, names ...string) {
	t.Helper()
	cs, err := s.Containers(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		var ok bool
		for _, c := range cs {
			ok = ok || (c.Service == name && c.State == "running" && c.Health == "healthy")
		}
		if !ok {
			t.Errorf("%s is not running and healthy: %+v", name, cs)
		}
	}
}

func TestActivepiecesKeepsItsDataInTheActivepiecesDatabaseOnPostgresAcrossDownAndUp(t *testing.T) { // AC12, AC13
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-activepieces-pg"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	specs := func() []config.Resolved {
		ap := spec(t, "activepieces")
		ap.Database = "postgres"
		return exposed(project, spec(t, "postgres"), ap)
	}
	upProject(t, s, specs()...)
	token := apSignUp(t, project)
	var out bytes.Buffer
	query := `select count(*) from information_schema.tables where table_name = 'user_identity'`
	if err := s.Compose(ctx, nil, &out, &out, "exec", "-T", "postgres", "psql", "-U", "postgres", "-d", "activepieces", "-tAc", query); err != nil || strings.TrimSpace(out.String()) != "1" {
		t.Errorf("Activepieces tables in postgres: %q, %v", out.String(), err)
	}
	if err := s.Down(ctx, false, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	upProject(t, s, specs()...)
	if got := apFlag(t, project, "USER_CREATED"); got != true {
		t.Errorf("USER_CREATED after down and up = %v", got)
	}
	if code, b := apRequest(t, project, http.MethodGet, "/api/v1/projects", token, ""); code != http.StatusOK {
		t.Errorf("old token answered %d: %s", code, b)
	}
}

func TestActivepiecesQueueModeRunsWorkersOnPostgresAndRedis(t *testing.T) { // AC15, AC19
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-activepieces-queue"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	ap := spec(t, "activepieces")
	ap.Database, ap.Queue, ap.Workers = "postgres", true, 2
	upProject(t, s, exposed(project, spec(t, "postgres"), spec(t, "redis"), ap)...)
	apSignUp(t, project)
	healthyContainers(t, s, "activepieces", "activepieces-worker-1", "activepieces-worker-2")
}

func TestActivepiecesEmailArrivesInMailpitWhenMailpitIsInTheStack(t *testing.T) { // AC20
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-activepieces-mail"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	upProject(t, s, exposed(project, spec(t, "mailpit"), spec(t, "activepieces"))...)
	token := apSignUp(t, project)
	if code, b := apRequest(t, project, http.MethodPost, "/api/v1/user-invitations", token,
		`{"email":"guest@example.com","type":"PLATFORM","platformRole":"MEMBER"}`); code != http.StatusCreated {
		t.Fatalf("invitation answered %d: %s", code, b)
	}
	var found bool
	for i := 0; i < 20 && !found; i++ {
		req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1/api/v1/messages", nil)
		req.Host = "mailpit." + project + ".localhost"
		if resp, err := http.DefaultClient.Do(req); err == nil {
			b, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			found = strings.Contains(string(b), "guest@example.com") && strings.Contains(string(b), "invited")
		}
		if !found {
			time.Sleep(time.Second)
		}
	}
	if !found {
		t.Error("the invitation email did not arrive in Mailpit")
	}
}

func TestActivepiecesAndN8NRunInQueueModeSideBySideOnTheSameRedis(t *testing.T) { // AC37
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-ap-n8n-queue"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	ap, n8n := spec(t, "activepieces"), spec(t, "n8n")
	ap.Database, ap.Queue, ap.Workers = "postgres", true, 1
	n8n.Database, n8n.Queue, n8n.Workers = "postgres", true, 1
	upProject(t, s, exposed(project, spec(t, "postgres"), spec(t, "redis"), n8n, ap)...)
	apSignUp(t, project)
	if code := n8nLogin(t, project, "admin@example.com", "Devstack-admin1"); code != http.StatusOK {
		t.Errorf("n8n login answered %d", code)
	}
	healthyContainers(t, s, "n8n", "n8n-worker-1", "activepieces", "activepieces-worker-1")
}

func TestActivepiecesGetsOneConnectionPerRunningServiceAndAddsThemOnlyOnce(t *testing.T) { // AC21, AC22, AC23, AC24
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-activepieces-conns"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	ap := spec(t, "activepieces")
	specs := exposed(project, spec(t, "postgres"), spec(t, "rabbitmq"), spec(t, "mailpit"), spec(t, "redis"), ap)
	upProject(t, s, specs...)
	apSpec := specs[len(specs)-1]
	if ok, err := s.EnsureActivepiecesAdmin(ctx, apSpec, io.Discard); err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	cs, err := s.Containers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	conns := ActivepiecesConnections(cs, nil)
	var names []string
	for _, c := range conns {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, ","); got != "postgres,rabbitmq,mailpit" {
		t.Fatalf("connections = %q", got)
	}
	// Activepieces downloads its pieces from the internet on its first start, so this can take minutes.
	var out strings.Builder
	if err := s.AddActivepiecesConnections(ctx, apSpec, conns, &out); err != nil {
		t.Fatalf("add: %v\n%s", err, out.String())
	}
	for _, name := range names {
		if !strings.Contains(out.String(), "activepieces: added connection \""+name+"\"\n") {
			t.Errorf("no added line for %s in %q", name, out.String())
		}
	}
	// Add-only: a second run finds them all and prints nothing.
	out.Reset()
	if err := s.AddActivepiecesConnections(ctx, apSpec, conns, &out); err != nil || out.String() != "" {
		t.Errorf("second run: err=%v output=%q", err, out.String())
	}
	// Activepieces itself lists them, and validated each by connecting to the service.
	code, b := apRequest(t, project, http.MethodPost, "/api/v1/authentication/sign-in", "", `{"email":"admin@example.com","password":"Devstack-admin1"}`)
	var login struct{ Token, ProjectID string }
	if err := json.Unmarshal(b, &login); err != nil || code != http.StatusOK {
		t.Fatalf("sign-in %d: %v\n%s", code, err, b)
	}
	_, b = apRequest(t, project, http.MethodGet, "/api/v1/app-connections?limit=100&projectId="+login.ProjectID, login.Token, "")
	for _, name := range names {
		if !strings.Contains(string(b), `"displayName":"`+name+`"`) {
			t.Errorf("Activepieces does not list %q: %s", name, b)
		}
	}
}

func TestActivepiecesImportsFlowFilesDisabledAndOnlyOnce(t *testing.T) { // AC26, AC27, AC28, AC29
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const project = "itest-activepieces-flows"
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	specs := exposed(project, spec(t, "activepieces"))
	upProject(t, s, specs...)
	ap := specs[0]
	if ok, err := s.EnsureActivepiecesAdmin(ctx, ap, io.Discard); err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	// An export of an enabled webhook flow, as Activepieces' Export writes it.
	export := `{"name":"Hook","type":"SHARED","metadata":{"externalId":"OLDEXT"},"status":"PUBLISHED","flows":[{"displayName":"Hook","valid":true,"schemaVersion":"28","notes":[],
	"trigger":{"name":"trigger","valid":true,"displayName":"Catch Webhook","type":"PIECE_TRIGGER","lastUpdatedDate":"2026-01-01T00:00:00.000Z",
	"settings":{"pieceName":"@activepieces/piece-webhook","pieceVersion":"~0.1.0","triggerName":"catch_webhook","input":{"authType":"none","authFields":{}},"propertySettings":{}},
	"nextAction":{"name":"step_1","type":"CODE","valid":true,"displayName":"Code","lastUpdatedDate":"2026-01-01T00:00:00.000Z","settings":{"input":{},"sourceCode":{"code":"export const code = async (inputs) => { return true; };","packageJson":"{}"},"errorHandlingOptions":{"continueOnFailure":{"value":false},"retryOnFailure":{"value":false}}}}}}]}`
	dir := t.TempDir()
	for name, content := range map[string]string{"hook.json": export, "broken.json": `{"flows": [`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ap.Workflows = dir
	var out strings.Builder
	err := s.ImportActivepiecesFlows(ctx, ap, &out)
	if out.String() != "activepieces: imported flow \"Hook\"\n" {
		t.Errorf("output = %q", out.String())
	}
	if err == nil || !strings.Contains(err.Error(), "cannot import flow file broken.json: not valid JSON") {
		t.Errorf("err = %v", err)
	}
	code, b := apRequest(t, project, http.MethodPost, "/api/v1/authentication/sign-in", "", `{"email":"admin@example.com","password":"Devstack-admin1"}`)
	var login struct{ Token, ProjectID string }
	if err := json.Unmarshal(b, &login); err != nil || code != http.StatusOK {
		t.Fatalf("sign-in %d: %v\n%s", code, err, b)
	}
	listed := func() []struct {
		ID, Status string
		Version    struct{ DisplayName string }
	} {
		_, b := apRequest(t, project, http.MethodGet, "/api/v1/flows?limit=100&projectId="+login.ProjectID, login.Token, "")
		var page struct {
			Data []struct {
				ID, Status string
				Version    struct{ DisplayName string }
			}
		}
		if err := json.Unmarshal(b, &page); err != nil {
			t.Fatalf("flows: %v\n%s", err, b)
		}
		return page.Data
	}
	flows := listed()
	if len(flows) != 1 || flows[0].Version.DisplayName != "Hook" || flows[0].Status != "DISABLED" {
		t.Fatalf("flows = %+v", flows)
	}
	// The imported flow keeps its steps.
	_, b = apRequest(t, project, http.MethodGet, "/api/v1/flows/"+flows[0].ID+"/template", login.Token, "")
	if !strings.Contains(string(b), "catch_webhook") || !strings.Contains(string(b), "step_1") {
		t.Errorf("template = %s", b)
	}
	// A second run finds the flow present and imports nothing.
	out.Reset()
	if err := s.ImportActivepiecesFlows(ctx, ap, &out); out.String() != "" || err == nil || len(listed()) != 1 {
		t.Errorf("second run: output=%q err=%v flows=%d", out.String(), err, len(listed()))
	}
}

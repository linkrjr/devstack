package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
)

// fakeSuperset answers the slice of Superset's REST API devstack uses. It
// records the databases created and rejects calls without the admin's token
// or, on creating, without the CSRF token it handed out.
type fakeSuperset struct {
	user, password string
	existing       []string
	failCreate     map[string]string // database name -> error message
	created        []map[string]any
	hosts          []string
}

func (f *fakeSuperset) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.hosts = append(f.hosts, r.Host)
	switch {
	case r.URL.Path == "/api/v1/security/login":
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["username"] != f.user || body["password"] != f.password {
			http.Error(w, `{"message":"Bad username or password"}`, http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"access_token":"tok"}`)
	case r.Header.Get("Authorization") != "Bearer tok":
		http.Error(w, `{"msg":"Missing Authorization Header"}`, http.StatusUnauthorized)
	case r.URL.Path == "/api/v1/security/csrf_token/":
		fmt.Fprint(w, `{"result":"csrf"}`)
	case r.URL.Path == "/api/v1/database/" && r.Method == http.MethodGet:
		var rows []string
		for _, n := range f.existing {
			rows = append(rows, fmt.Sprintf(`{"database_name":%q}`, n))
		}
		fmt.Fprintf(w, `{"result":[%s]}`, strings.Join(rows, ","))
	case r.URL.Path == "/api/v1/database/" && r.Method == http.MethodPost:
		if r.Header.Get("X-CSRFToken") != "csrf" {
			http.Error(w, `{"message":"The CSRF token is missing."}`, http.StatusBadRequest)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if msg, ok := f.failCreate[body["database_name"].(string)]; ok {
			w.WriteHeader(http.StatusUnprocessableEntity)
			fmt.Fprintf(w, `{"message":%q}`, msg)
			return
		}
		f.created = append(f.created, body)
		w.WriteHeader(http.StatusCreated)
		fmt.Fprint(w, `{"id":1}`)
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeSuperset) names() []string {
	var out []string
	for _, c := range f.created {
		out = append(out, c["database_name"].(string))
	}
	return out
}

func serveSuperset(t *testing.T, f *fakeSuperset) supersetAPI {
	t.Helper()
	if f.user == "" {
		f.user, f.password = "admin", "admin"
	}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	return supersetAPI{base: "http://127.0.0.1:" + strconv.Itoa(port), host: "superset.p.localhost", user: "admin", password: "admin"}
}

func running(services ...string) []Container {
	var cs []Container
	for _, s := range services {
		cs = append(cs, Container{Service: s, State: "running", Health: "healthy"})
	}
	return cs
}

func uris(cs []connection) map[string]string {
	out := map[string]string{}
	for _, c := range cs {
		out[c.name] = c.uri
	}
	return out
}

func TestSupersetConnectionsAreThePostgresAndMySQLWritersByStackNetworkNameWithTheDriverSchemes(t *testing.T) {
	got := uris(supersetConnections(running("superset", "postgres", "mysql"), nil))
	want := map[string]string{
		"postgres": "postgresql+psycopg2://postgres:postgres@postgres:5432/postgres",
		"mysql":    "mysql+pymysql://root:mysql@mysql:3306/devstack",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("connections = %v, want %v", got, want)
	}
}

func TestSupersetConnectionsIncludeTheReaderOnlyWhenItsContainerRuns(t *testing.T) {
	got := uris(supersetConnections(running("superset", "postgres", "postgres-reader", "mysql"), nil))
	if want := "postgresql+psycopg2://postgres:postgres@postgres-reader:5432/postgres"; got["postgres (reader)"] != want {
		t.Errorf("postgres (reader) = %q, want %q", got["postgres (reader)"], want)
	}
	if _, ok := got["mysql (reader)"]; ok {
		t.Errorf("mysql (reader) registered without a reader: %v", got)
	}
}

func TestSupersetConnectionsUseTheRecordedCredentialsAndEscapeThemInTheURL(t *testing.T) {
	settings := map[string]Settings{"mysql": {Credentials: map[string]string{"user": "app", "password": "p@ss/w:rd", "database": "shop"}}}
	got := uris(supersetConnections(running("superset", "mysql"), settings))
	if want := "mysql+pymysql://app:p%40ss%2Fw%3Ard@mysql:3306/shop"; got["mysql"] != want {
		t.Errorf("mysql = %q, want %q", got["mysql"], want)
	}
}

func TestSupersetConnectionsAreEmptyWhenSupersetIsNotRunning(t *testing.T) {
	cs := []Container{{Service: "superset", State: "exited"}, {Service: "postgres", State: "running"}}
	if got := supersetConnections(cs, nil); len(got) != 0 {
		t.Errorf("connections = %v, want none", got)
	}
}

func TestSupersetConnectionsSkipAServiceThatIsNotRunning(t *testing.T) {
	cs := append(running("superset"), Container{Service: "postgres", State: "exited"})
	if got := supersetConnections(cs, nil); len(got) != 0 {
		t.Errorf("connections = %v, want none", got)
	}
}

func TestAddConnectionsCreatesTheMissingOnesAndPrintsALineForEach(t *testing.T) {
	f := &fakeSuperset{}
	api := serveSuperset(t, f)
	var out bytes.Buffer
	conns := []connection{{"postgres", "postgresql+psycopg2://u:p@postgres:5432/d"}, {"mysql", "mysql+pymysql://u:p@mysql:3306/d"}}
	if err := api.addConnections(context.Background(), conns, &out); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.names(), []string{"postgres", "mysql"}) {
		t.Errorf("created = %v", f.names())
	}
	if got, want := out.String(), "  superset: added connection \"postgres\"\n  superset: added connection \"mysql\"\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestAddConnectionsSendsTheURIAndExposesTheDatabaseInSQLLab(t *testing.T) {
	f := &fakeSuperset{}
	api := serveSuperset(t, f)
	if err := api.addConnections(context.Background(), []connection{{"mysql", "mysql+pymysql://u:p@mysql:3306/d"}}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if c := f.created[0]; c["sqlalchemy_uri"] != "mysql+pymysql://u:p@mysql:3306/d" || c["expose_in_sqllab"] != true {
		t.Errorf("created %v", c)
	}
}

func TestAddConnectionsLeavesAnExistingConnectionAloneAndPrintsNothing(t *testing.T) {
	f := &fakeSuperset{existing: []string{"postgres", "mine"}}
	api := serveSuperset(t, f)
	var out bytes.Buffer
	if err := api.addConnections(context.Background(), []connection{{"postgres", "postgresql+psycopg2://u:p@postgres:5432/d"}}, &out); err != nil {
		t.Fatal(err)
	}
	if len(f.created) != 0 || out.Len() != 0 {
		t.Errorf("created %v and printed %q, want neither", f.names(), out.String())
	}
}

func TestAddConnectionsAddsOnlyTheMissingOneWhenAnotherExists(t *testing.T) {
	f := &fakeSuperset{existing: []string{"postgres"}}
	api := serveSuperset(t, f)
	conns := []connection{{"postgres", "x"}, {"postgres (reader)", "y"}}
	if err := api.addConnections(context.Background(), conns, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.names(), []string{"postgres (reader)"}) {
		t.Errorf("created = %v", f.names())
	}
}

func TestAddConnectionsFailsNamingTheConnectionAndSupersetsReason(t *testing.T) {
	f := &fakeSuperset{failCreate: map[string]string{"mysql": "Connection failed, please check your connection settings."}}
	api := serveSuperset(t, f)
	err := api.addConnections(context.Background(), []connection{{"mysql", "mysql+pymysql://u:p@mysql:3306/d"}}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), `"mysql"`) || !strings.Contains(err.Error(), "Connection failed, please check your connection settings.") {
		t.Errorf("err = %v, want it to name the connection and the reason", err)
	}
}

func TestAddConnectionsFailsNamingTheConnectionWhenTheLoginIsRefused(t *testing.T) {
	api := serveSuperset(t, &fakeSuperset{})
	api.password = "wrong"
	err := api.addConnections(context.Background(), []connection{{"postgres", "x"}}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), `"postgres"`) || !strings.Contains(err.Error(), "Bad username or password") {
		t.Errorf("err = %v, want it to name the connection and the login failure", err)
	}
}

func TestRegisterConnectionsLogsInWithTheRecordedAdminAndTheProxyHostnameOfTheProject(t *testing.T) {
	f := &fakeSuperset{user: "u", password: "p"}
	port := serveSuperset(t, f).base[len("http://127.0.0.1:"):]
	var calls [][]string
	s := Stack{Name: "p", Host: "shop", run: scripted(&calls, map[string]string{
		"-q":      "id1\n",
		"inspect": `{"devstack.service":"superset","devstack.settings":"{\"credentials\":{\"user\":\"u\",\"password\":\"p\"}}"}` + "\n",
	})}
	var out bytes.Buffer
	p, _ := strconv.Atoi(port)
	if err := s.registerConnections(context.Background(), running("superset", "postgres"), p, &out); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.names(), []string{"postgres"}) {
		t.Errorf("created = %v", f.names())
	}
	if want := "superset.shop.localhost:" + port; f.hosts[0] != want {
		t.Errorf("Host header = %q, want %q", f.hosts[0], want)
	}
}

func TestRegisterConnectionsDoesNothingWithoutAnyConnectionToAdd(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "p", run: scripted(&calls, nil)}
	if err := s.registerConnections(context.Background(), running("superset"), 80, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 0 {
		t.Errorf("ran docker %v, want nothing", calls)
	}
}

// proxyAt points the global config's proxy port at port for the test.
func proxyAt(t *testing.T, port string) {
	t.Helper()
	path := t.TempDir() + "/config.yaml"
	if err := os.WriteFile(path, []byte("proxy:\n  port: "+port+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := config.GlobalPath
	config.GlobalPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { config.GlobalPath = old })
}

func supersetAndPostgres(t *testing.T) []config.Resolved {
	t.Helper()
	specs, err := config.Resolve([]string{"superset", "postgres"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return specs
}

func TestUpAddsTheConnectionsOnceSupersetAndPostgresAreHealthy(t *testing.T) {
	f := &fakeSuperset{}
	proxyAt(t, serveSuperset(t, f).base[len("http://127.0.0.1:"):])
	d := &fakeDocker{snapshots: [][]Container{append(healthy("superset", "postgres"), Container{Service: "superset-init", State: "exited"})}}
	progress, err := up(t, d, time.Second, supersetAndPostgres(t)...)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.names(), []string{"postgres"}) || !strings.Contains(progress, `superset: added connection "postgres"`) {
		t.Errorf("created %v, progress %q", f.names(), progress)
	}
}

func TestUpFailsNamingTheConnectionWhenItCannotBeAdded(t *testing.T) {
	f := &fakeSuperset{failCreate: map[string]string{"postgres": "no route to host"}}
	proxyAt(t, serveSuperset(t, f).base[len("http://127.0.0.1:"):])
	d := &fakeDocker{snapshots: [][]Container{append(healthy("superset", "postgres"), Container{Service: "superset-init", State: "exited"})}}
	_, err := up(t, d, time.Second, supersetAndPostgres(t)...)
	if err == nil || !strings.Contains(err.Error(), `"postgres"`) || !strings.Contains(err.Error(), "no route to host") {
		t.Errorf("err = %v, want the connection and the reason", err)
	}
}

package catalog

import (
	"strings"
	"testing"
)

func TestActivepiecesIsServedOnlyThroughTheProxyAtItsOwnHostname(t *testing.T) {
	s := byName(t, "activepieces")
	if s.Version != "0.95.0" || len(s.Ports()) != 0 || s.Description == "" || s.Group != "AI Agents" {
		t.Errorf("version=%q ports=%v description=%q group=%q", s.Version, s.Ports(), s.Description, s.Group)
	}
	rs := s.Routes()
	if len(rs) != 1 || rs[0].Sub != "activepieces" || rs[0].Port != 80 {
		t.Errorf("routes = %+v", rs)
	}
	if got := s.Containers[0].Ref(s.Version); got != "activepieces/activepieces:0.95.0" {
		t.Errorf("image = %q", got)
	}
	if len(s.Containers) != 1 || len(s.Containers[0].HealthCheck) == 0 || !strings.Contains(strings.Join(s.Containers[0].HealthCheck, " "), "/api/v1/health") {
		t.Errorf("containers = %+v", s.Containers)
	}
}

func TestActivepiecesHasAnAdminLoginWithDefaults(t *testing.T) {
	d := byName(t, "activepieces").Defaults()
	if d.Cred["email"] != "admin@example.com" || d.Cred["password"] != "Devstack-admin1" || len(d.Cred) != 2 {
		t.Errorf("credentials = %v", d.Cred)
	}
}

func activepiecesEnv(t *testing.T, v Values, port int) map[string]string {
	t.Helper()
	s := byName(t, "activepieces")
	v.Expose(s.Routes(), "app", port)
	out := map[string]string{}
	for _, e := range s.Containers[0].Env {
		got, err := Render(e.Template, v)
		if err != nil {
			t.Fatalf("%s: %v", e.Key, err)
		}
		out[e.Key] = got
	}
	return out
}

func TestActivepiecesUsesTheProxyURLSendsNoTelemetryAndFixedSecrets(t *testing.T) {
	s := byName(t, "activepieces")
	env := activepiecesEnv(t, s.Defaults(), 80)
	for k, want := range map[string]string{
		"AP_FRONTEND_URL":      "http://activepieces.app.localhost",
		"AP_TELEMETRY_ENABLED": "false",
	} {
		if env[k] != want {
			t.Errorf("%s = %q, want %q", k, env[k], want)
		}
	}
	// The key is used as 32 raw bytes (AES-256).
	if len(env["AP_ENCRYPTION_KEY"]) != 32 || env["AP_JWT_SECRET"] == "" {
		t.Errorf("secrets: key=%q jwt=%q", env["AP_ENCRYPTION_KEY"], env["AP_JWT_SECRET"])
	}
	// The proxy port is part of the URL when it is not 80.
	if got := activepiecesEnv(t, s.Defaults(), 8080)["AP_FRONTEND_URL"]; got != "http://activepieces.app.localhost:8080" {
		t.Errorf("URL = %q", got)
	}
}

func TestActivepiecesRunsOnPGliteWithAnInMemoryQueueByDefault(t *testing.T) {
	s := byName(t, "activepieces")
	if len(s.Databases) == 0 || s.Databases[0].Name != "pglite" || s.Databases[0].Label != "use the embedded PGlite database" || s.Databases[0].Service != "" {
		t.Fatalf("databases = %+v", s.Databases)
	}
	got := map[string]string{}
	for _, e := range s.Databases[0].Env {
		got[e.Key], _ = Render(e.Template, Values{})
	}
	if got["AP_DB_TYPE"] != "PGLITE" {
		t.Errorf("pglite env = %v", got)
	}
	if env := activepiecesEnv(t, s.Defaults(), 80); env["AP_REDIS_TYPE"] != "MEMORY" {
		t.Errorf("AP_REDIS_TYPE = %q", env["AP_REDIS_TYPE"])
	}
}

func TestActivepiecesKeepsItsDataInAVolume(t *testing.T) {
	if v := byName(t, "activepieces").Containers[0].Volume; v != "/root/.activepieces" {
		t.Errorf("volume = %q", v)
	}
}

func TestActivepiecesEnvAndConnectionDetails(t *testing.T) {
	s := byName(t, "activepieces")
	v := exposed(s)
	want := map[string]string{
		"ACTIVEPIECES_URL":            "http://activepieces.app.localhost",
		"ACTIVEPIECES_WEBHOOK_URL":    "http://activepieces.app.localhost/api/v1/webhooks",
		"ACTIVEPIECES_ADMIN_EMAIL":    "admin@example.com",
		"ACTIVEPIECES_ADMIN_PASSWORD": "Devstack-admin1",
	}
	if len(s.Env) != len(want) {
		t.Errorf("env = %v", s.Env)
	}
	for _, e := range s.Env {
		if got, _ := Render(e.Template, v); got != want[e.Key] {
			t.Errorf("%s = %q, want %q", e.Key, got, want[e.Key])
		}
	}
	var lines []string
	for _, d := range s.Connection {
		got, _ := Render(d.Template, v)
		lines = append(lines, d.Label+": "+got)
	}
	all := strings.Join(lines, "\n")
	for _, w := range []string{"http://activepieces.app.localhost (admin@example.com / Devstack-admin1)", "http://activepieces.app.localhost/api/v1/webhooks"} {
		if !strings.Contains(all, w) {
			t.Errorf("connection lacks %q:\n%s", w, all)
		}
	}
}

func TestActivepiecesKeepsItsDataInPGliteOrThePostgresDatabaseNamedActivepieces(t *testing.T) { // AC13, AC14
	s := byName(t, "activepieces")
	if len(s.Databases) != 2 || s.Databases[0].Name != "pglite" || s.Databases[1].Name != "postgres" {
		t.Fatalf("databases = %+v", s.Databases)
	}
	pg := s.Databases[1]
	if pg.Service != "postgres" || pg.Label != "use the PostgreSQL database" {
		t.Fatalf("postgres = %+v", pg)
	}
	if len(pg.Setup) != 1 || pg.Setup[0].Name != "activepieces-db" {
		t.Errorf("setup = %+v", pg.Setup)
	}
	v := Values{DB: map[string]string{"host": "postgres", "port": "5432", "user": "u", "password": "p@ss", "database": "postgres"}}
	got := map[string]string{}
	for _, e := range pg.Env {
		got[e.Key], _ = Render(e.Template, v)
	}
	for k, want := range map[string]string{
		"AP_DB_TYPE": "POSTGRES", "AP_POSTGRES_HOST": "postgres", "AP_POSTGRES_PORT": "5432",
		"AP_POSTGRES_DATABASE": "activepieces", "AP_POSTGRES_USERNAME": "u", "AP_POSTGRES_PASSWORD": "p@ss",
	} {
		if got[k] != want {
			t.Errorf("%s = %q, want %q", k, got[k], want)
		}
	}
}

func TestActivepiecesQueueModeUsesRedisAndAllowsOneToEightWorkers(t *testing.T) { // AC15, AC16
	q := byName(t, "activepieces").Queue
	if q == nil || q.Service != "redis" || q.MaxWorkers != 8 || q.Database != "postgres" || q.Label != "queue mode with Redis workers" {
		t.Fatalf("queue = %+v", q)
	}
	if got := q.WorkerName(3); got != "activepieces-worker-3" {
		t.Errorf("worker name = %q", got)
	}
	if q.Worker.Role != "worker" || len(q.Worker.Routes) != 0 || len(q.Worker.Ports) != 0 || len(q.Worker.HealthCheck) == 0 {
		t.Errorf("worker = %+v", q.Worker)
	}
	if got := q.Worker.Ref("0.95.0"); got != "activepieces/activepieces:0.95.0" {
		t.Errorf("worker image = %q", got)
	}
	env := map[string]string{}
	for _, e := range append(append([]EnvVar{}, q.Env...), q.MainEnv...) {
		env[e.Key] = e.Template
	}
	for k, want := range map[string]string{"AP_REDIS_TYPE": "STANDALONE", "AP_REDIS_HOST": "redis", "AP_REDIS_PORT": "6379", "AP_CONTAINER_TYPE": "APP"} {
		if env[k] != want {
			t.Errorf("queue env %s = %q, want %q", k, env[k], want)
		}
	}
	wenv := map[string]string{}
	for _, e := range q.Worker.Env {
		wenv[e.Key] = e.Template
	}
	// A worker runs only flows: it talks to the main container on the stack network, with the same secrets.
	if wenv["AP_CONTAINER_TYPE"] != "WORKER" || wenv["AP_FRONTEND_URL"] != "http://activepieces" || wenv["AP_JWT_SECRET"] == "" || wenv["AP_ENCRYPTION_KEY"] == "" {
		t.Errorf("worker env = %v", wenv)
	}
	if len(q.Worker.DependsOn) != 1 || q.Worker.DependsOn[0] != "activepieces" {
		t.Errorf("worker depends on %v", q.Worker.DependsOn)
	}
}

func TestEveryActivepiecesContainerIncludesTheWorkersTheServiceCanRun(t *testing.T) {
	var workers []string
	for _, c := range byName(t, "activepieces").Every() {
		if c.Role == "worker" {
			workers = append(workers, c.Name)
		}
	}
	if len(workers) != 8 || workers[0] != "activepieces-worker-1" || workers[7] != "activepieces-worker-8" {
		t.Errorf("workers = %v", workers)
	}
}

func TestActivepiecesSendsItsEmailToMailpitsSMTPPortOnTheStackNetwork(t *testing.T) { // AC20
	m := byName(t, "activepieces").Mail
	if m == nil || m.Service != "mailpit" || len(m.Connection) != 1 {
		t.Fatalf("mail = %+v", m)
	}
	got := map[string]string{}
	for _, e := range m.Env {
		got[e.Key], _ = Render(e.Template, Values{})
	}
	for k, want := range map[string]string{"AP_SMTP_HOST": "mailpit", "AP_SMTP_PORT": "1025"} {
		if got[k] != want {
			t.Errorf("%s = %q, want %q", k, got[k], want)
		}
	}
	// Activepieces sends only when it has a login for the server too; Mailpit takes any.
	for _, k := range []string{"AP_SMTP_USERNAME", "AP_SMTP_PASSWORD", "AP_SMTP_SENDER_EMAIL"} {
		if got[k] == "" {
			t.Errorf("%s is not set", k)
		}
	}
}

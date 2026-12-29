package catalog

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func TestN8NIsServedOnlyThroughTheProxyAtItsOwnHostname(t *testing.T) {
	s := byName(t, "n8n")
	if s.Version != "3.7.6" || len(s.Ports()) != 0 || s.Description == "" {
		t.Errorf("version=%q ports=%v description=%q", s.Version, s.Ports(), s.Description)
	}
	rs := s.Routes()
	if len(rs) != 1 || rs[0].Sub != "n8n" || rs[0].Port != 5678 {
		t.Errorf("routes = %+v", rs)
	}
	if got := s.Containers[0].Ref(s.Version); got != "docker.n8n.io/n8nio/n8n:3.7.6" {
		t.Errorf("image = %q", got)
	}
}

func TestN8NHasAnOwnerLoginWithDefaults(t *testing.T) {
	d := byName(t, "n8n").Defaults()
	if d.Cred["email"] != "admin@example.com" || d.Cred["password"] != "Devstack-admin1" || len(d.Cred) != 2 {
		t.Errorf("credentials = %v", d.Cred)
	}
}

func n8nEnv(t *testing.T, v Values) map[string]string {
	t.Helper()
	s := byName(t, "n8n")
	v.Expose(s.Routes(), "app", 80)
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

func TestN8NGetsTheOwnerAsABcryptHashOfThePasswordNeverThePassword(t *testing.T) {
	env := n8nEnv(t, byName(t, "n8n").Defaults())
	if env["N8N_INSTANCE_OWNER_MANAGED_BY_ENV"] != "true" || env["N8N_INSTANCE_OWNER_EMAIL"] != "admin@example.com" {
		t.Errorf("owner env = %v", env)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(env["N8N_INSTANCE_OWNER_PASSWORD_HASH"]), []byte("Devstack-admin1")); err != nil {
		t.Errorf("hash %q does not match the password: %v", env["N8N_INSTANCE_OWNER_PASSWORD_HASH"], err)
	}
	for k, v := range env {
		if strings.Contains(v, "Devstack-admin1") {
			t.Errorf("%s holds the plain password", k)
		}
	}
}

func TestN8NUsesTheProxyURLForEditorAndWebhooksAndSendsNoTelemetry(t *testing.T) {
	v := byName(t, "n8n").Defaults()
	env := n8nEnv(t, v)
	for k, want := range map[string]string{
		"N8N_EDITOR_BASE_URL":               "http://n8n.app.localhost",
		"WEBHOOK_URL":                       "http://n8n.app.localhost/",
		"N8N_DIAGNOSTICS_ENABLED":           "false",
		"N8N_VERSION_NOTIFICATIONS_ENABLED": "false",
		"N8N_ENCRYPTION_KEY":                env["N8N_ENCRYPTION_KEY"],
	} {
		if env[k] != want || want == "" {
			t.Errorf("%s = %q, want %q", k, env[k], want)
		}
	}
	// The proxy port is part of the URLs when it is not 80.
	s := byName(t, "n8n")
	v.Expose(s.Routes(), "app", 8080)
	got, _ := Render("{{.URL.ui}}", v)
	if got != "http://n8n.app.localhost:8080" {
		t.Errorf("URL = %q", got)
	}
}

func TestN8NEnvAndConnectionDetails(t *testing.T) {
	s := byName(t, "n8n")
	v := exposed(s)
	want := map[string]string{
		"N8N_URL":            "http://n8n.app.localhost",
		"N8N_WEBHOOK_URL":    "http://n8n.app.localhost/webhook",
		"N8N_OWNER_EMAIL":    "admin@example.com",
		"N8N_OWNER_PASSWORD": "Devstack-admin1",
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
	for _, w := range []string{"http://n8n.app.localhost (admin@example.com / Devstack-admin1)", "http://n8n.app.localhost/webhook"} {
		if !strings.Contains(all, w) {
			t.Errorf("connection lacks %q:\n%s", w, all)
		}
	}
}

func TestN8NKeepsItsDataInAVolume(t *testing.T) {
	if v := byName(t, "n8n").Containers[0].Volume; v != "/home/node/.n8n" {
		t.Errorf("volume = %q", v)
	}
}

func TestN8NKeepsItsDataInSQLiteOrThePostgresDatabaseNamedN8N(t *testing.T) {
	s := byName(t, "n8n")
	if len(s.Databases) != 2 || s.Databases[0].Name != "sqlite" || s.Databases[0].Label != "use the internal SQLite database" || s.Databases[0].Service != "" {
		t.Fatalf("databases = %+v", s.Databases)
	}
	pg, ok := s.Database("postgres")
	if !ok || pg.Service != "postgres" || pg.Label != "use the PostgreSQL database" {
		t.Fatalf("postgres = %+v", pg)
	}
	if len(pg.Setup) != 1 || pg.Setup[0].Name != "n8n-db" {
		t.Errorf("setup = %+v", pg.Setup)
	}
	v := Values{DB: map[string]string{"host": "postgres", "port": "5432", "user": "u", "password": "p", "database": "postgres"}}
	got := map[string]string{}
	for _, e := range pg.Env {
		got[e.Key], _ = Render(e.Template, v)
	}
	for k, want := range map[string]string{
		"DB_TYPE": "postgresdb", "DB_POSTGRESDB_HOST": "postgres", "DB_POSTGRESDB_PORT": "5432",
		"DB_POSTGRESDB_DATABASE": "n8n", "DB_POSTGRESDB_USER": "u", "DB_POSTGRESDB_PASSWORD": "p",
	} {
		if got[k] != want {
			t.Errorf("%s = %q, want %q", k, got[k], want)
		}
	}
}

func TestN8NQueueModeNeedsRedisAndAllowsOneToEightWorkers(t *testing.T) {
	q := byName(t, "n8n").Queue
	if q == nil || q.Service != "redis" || q.MaxWorkers != 8 {
		t.Fatalf("queue = %+v", q)
	}
	if got := q.WorkerName(3); got != "n8n-worker-3" {
		t.Errorf("worker name = %q", got)
	}
	if q.Worker.Role != "worker" || len(q.Worker.Routes) != 0 || len(q.Worker.Ports) != 0 || len(q.Worker.HealthCheck) == 0 {
		t.Errorf("worker = %+v", q.Worker)
	}
	if got := q.Worker.Ref("3.7.6"); got != "docker.n8n.io/n8nio/n8n:3.7.6" {
		t.Errorf("worker image = %q", got)
	}
}

func TestOnlyN8NAndActivepiecesHaveQueueMode(t *testing.T) {
	for _, s := range All() {
		if (s.Queue != nil) != (s.Name == "n8n" || s.Name == "activepieces") {
			t.Errorf("%s: queue = %v", s.Name, s.Queue)
		}
	}
}

func TestEveryN8NContainerIncludesTheWorkersTheServiceCanRun(t *testing.T) {
	var workers []string
	for _, c := range byName(t, "n8n").Every() {
		if c.Role == "worker" {
			workers = append(workers, c.Name)
		}
	}
	if len(workers) != 8 || workers[0] != "n8n-worker-1" || workers[7] != "n8n-worker-8" {
		t.Errorf("workers = %v", workers)
	}
}

func TestN8NSendsItsEmailToMailpitsSMTPPortOnTheStackNetwork(t *testing.T) {
	m := byName(t, "n8n").Mail
	if m == nil || m.Service != "mailpit" || len(m.Connection) != 1 {
		t.Fatalf("mail = %+v", m)
	}
	got := map[string]string{}
	for _, e := range m.Env {
		got[e.Key], _ = Render(e.Template, Values{})
	}
	for k, want := range map[string]string{"N8N_EMAIL_MODE": "smtp", "N8N_SMTP_HOST": "mailpit", "N8N_SMTP_PORT": "1025", "N8N_SMTP_SSL": "false"} {
		if got[k] != want {
			t.Errorf("%s = %q, want %q", k, got[k], want)
		}
	}
	if got["N8N_SMTP_SENDER"] == "" {
		t.Error("no sender")
	}
}

func TestOnlyN8NAndActivepiecesSendMail(t *testing.T) {
	for _, s := range All() {
		if (s.Mail != nil) != (s.Name == "n8n" || s.Name == "activepieces") {
			t.Errorf("%s: mail = %v", s.Name, s.Mail)
		}
	}
}

func TestN8NKeepsTheIDsOfImportedWorkflows(t *testing.T) {
	if got := n8nEnv(t, byName(t, "n8n").Defaults())["N8N_WORKFLOWS_ALLOW_CUSTOM_IDS"]; got != "true" {
		t.Errorf("N8N_WORKFLOWS_ALLOW_CUSTOM_IDS = %q", got)
	}
}

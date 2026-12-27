package stack

import (
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/linkrjr/infrastructure/internal/config"
)

func n8nSpec(t *testing.T) config.Resolved {
	t.Helper()
	sp := spec(t, "n8n")
	sp.Expose("app", 80)
	return sp
}

func TestDefinitionRunsN8NBehindTheProxyWithNoHostPort(t *testing.T) {
	svc := definition(t, "p", n8nSpec(t)).Services["n8n"]
	if svc.Image != "docker.n8n.io/n8nio/n8n:3.7.6" || len(svc.Ports) != 0 {
		t.Errorf("image=%q ports=%v", svc.Image, svc.Ports)
	}
	if svc.Labels["devstack.hosts"] != "n8n.app.localhost" || svc.Labels["traefik.http.services.p-n8n-ui.loadbalancer.server.port"] != "5678" {
		t.Errorf("labels = %v", svc.Labels)
	}
	if svc.Environment["WEBHOOK_URL"] != "http://n8n.app.localhost/" || svc.Environment["N8N_EDITOR_BASE_URL"] != "http://n8n.app.localhost" {
		t.Errorf("env = %v", svc.Environment)
	}
	if len(svc.Volumes) != 1 || svc.Volumes[0] != "n8n-data:/home/node/.n8n" {
		t.Errorf("volumes = %v", svc.Volumes)
	}
}

func TestDefinitionNeverPutsTheN8NPasswordInTheContainerEnvironmentOrLabels(t *testing.T) {
	sp := n8nSpec(t)
	sp.Values.Cred["password"] = "Secret-pass9"
	svc := definition(t, "p", sp).Services["n8n"]
	// Compose reads "$$" as "$".
	hash := strings.ReplaceAll(svc.Environment["N8N_INSTANCE_OWNER_PASSWORD_HASH"], "$$", "$")
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("Secret-pass9")); err != nil {
		t.Errorf("owner hash %q does not match the password: %v", hash, err)
	}
	for k, v := range svc.Environment {
		if strings.Contains(v, "Secret-pass9") {
			t.Errorf("env %s holds the plain password", k)
		}
	}
	for k, v := range svc.Labels {
		if strings.Contains(v, "Secret-pass9") {
			t.Errorf("label %s holds the plain password", k)
		}
	}
	// The recorded settings keep the email, which a later up logs in with.
	if got := svc.Labels[settingsLabel]; !strings.Contains(got, "admin@example.com") {
		t.Errorf("settings label = %q", got)
	}
}

func TestNotHealthyHintsAtALongerTimeoutForN8NsFirstStart(t *testing.T) {
	sp := n8nSpec(t)
	err := notHealthy([]config.Resolved{sp}, nil, false, "not healthy within 2m0s")
	for _, want := range []string{"n8n:", "devstack logs", "--timeout"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
}

func TestDefinitionPointsN8NAtTheN8NDatabaseOnPostgresAfterCreatingIt(t *testing.T) {
	pg := spec(t, "postgres")
	pg.Values.Cred["password"] = "p@ss"
	sp := n8nSpec(t)
	sp.Database = "postgres"
	f := definition(t, "p", pg, sp)
	n := f.Services["n8n"]
	for k, want := range map[string]string{
		"DB_TYPE": "postgresdb", "DB_POSTGRESDB_HOST": "postgres", "DB_POSTGRESDB_PORT": "5432",
		"DB_POSTGRESDB_DATABASE": "n8n", "DB_POSTGRESDB_USER": "postgres", "DB_POSTGRESDB_PASSWORD": "p@ss",
	} {
		if n.Environment[k] != want {
			t.Errorf("%s = %q, want %q", k, n.Environment[k], want)
		}
	}
	if n.DependsOn["n8n-db"].Condition != "service_completed_successfully" {
		t.Errorf("depends_on = %v", n.DependsOn)
	}
	if db := f.Services["n8n-db"]; db.Image != "postgres:18" {
		t.Errorf("n8n-db = %+v", db)
	}
}

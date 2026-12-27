package stack

import (
	"reflect"
	"strings"
	"testing"
	"time"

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

func queuedN8N(t *testing.T, workers int) config.Resolved {
	t.Helper()
	sp := n8nSpec(t)
	sp.Database, sp.Queue, sp.Workers = "postgres", true, workers
	return sp
}

func TestDefinitionRunsAWorkerContainerPerWorkerOnTheSamePostgresAndRedis(t *testing.T) {
	f := definition(t, "p", spec(t, "postgres"), spec(t, "redis"), queuedN8N(t, 2))
	main := f.Services["n8n"]
	for k, want := range map[string]string{
		"EXECUTIONS_MODE": "queue", "QUEUE_BULL_REDIS_HOST": "redis", "QUEUE_BULL_REDIS_PORT": "6379",
		"OFFLOAD_MANUAL_EXECUTIONS_TO_WORKERS": "true", "DB_TYPE": "postgresdb",
	} {
		if main.Environment[k] != want {
			t.Errorf("n8n %s = %q, want %q", k, main.Environment[k], want)
		}
	}
	for _, name := range []string{"n8n-worker-1", "n8n-worker-2"} {
		w, ok := f.Services[name]
		if !ok {
			t.Fatalf("no %s in %v", name, f.Services)
		}
		if w.Image != "docker.n8n.io/n8nio/n8n:3.7.6" || len(w.Ports) != 0 || w.Labels["traefik.enable"] != "" || w.Labels["devstack.service"] != "n8n" {
			t.Errorf("%s = %+v", name, w)
		}
		if !reflect.DeepEqual(w.Entrypoint, []string{"tini", "--", "/docker-entrypoint.sh", "worker"}) {
			t.Errorf("%s entrypoint = %v", name, w.Entrypoint)
		}
		for _, k := range []string{"EXECUTIONS_MODE", "QUEUE_BULL_REDIS_HOST", "DB_POSTGRESDB_HOST", "DB_POSTGRESDB_PASSWORD", "N8N_ENCRYPTION_KEY"} {
			if w.Environment[k] == "" || w.Environment[k] != main.Environment[k] {
				t.Errorf("%s %s = %q, main has %q", name, k, w.Environment[k], main.Environment[k])
			}
		}
		if w.DependsOn["n8n"].Condition != "service_healthy" {
			t.Errorf("%s depends_on = %v", name, w.DependsOn)
		}
	}
	if _, ok := f.Services["n8n-worker-3"]; ok {
		t.Error("more workers than asked for")
	}
	if got := main.Labels[settingsLabel]; !strings.Contains(got, `"queue":true`) || !strings.Contains(got, `"workers":2`) {
		t.Errorf("settings label = %q", got)
	}
}

func TestDefinitionGivesN8NNoWorkersOutsideQueueMode(t *testing.T) {
	f := definition(t, "p", n8nSpec(t))
	if len(f.Services) != 1 {
		t.Errorf("services = %v", f.Services)
	}
	if got := f.Services["n8n"].Environment["EXECUTIONS_MODE"]; got != "" {
		t.Errorf("EXECUTIONS_MODE = %q", got)
	}
}

func TestUpFailsBeforeStartingAnythingNamingRedisAndQueueWhenQueueModeHasNoRedis(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{nil, healthy("n8n")}}
	_, err := up(t, f, time.Second, spec(t, "postgres"), queuedN8N(t, 1))
	if err == nil || !strings.Contains(err.Error(), "redis") || !strings.Contains(err.Error(), "queue") {
		t.Fatalf("err = %v, want one naming redis and queue", err)
	}
	if f.upCalls() != 0 || f.callsWith("pull") != 0 {
		t.Errorf("up started something before failing: %v", f.calls)
	}
}

func TestUpAcceptsQueueModeWhenRedisIsBeingStartedOrAlreadyRunning(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{nil, append(healthy("postgres", "redis", "n8n", "n8n-worker-1"), Container{Service: "n8n-db", State: "exited"})}}
	if _, err := up(t, f, time.Second, resolved(t, "redis", nil), spec(t, "postgres"), queuedN8N(t, 1)); err != nil {
		t.Errorf("redis being started: %v", err)
	}
	f = &fakeDocker{snapshots: [][]Container{healthy("redis"), append(healthy("postgres", "redis", "n8n", "n8n-worker-1"), Container{Service: "n8n-db", State: "exited"})}}
	if _, err := up(t, f, time.Second, spec(t, "postgres"), queuedN8N(t, 1)); err != nil {
		t.Errorf("redis already running: %v", err)
	}
}

func TestNotHealthyNamesAnUnhealthyN8NWorker(t *testing.T) {
	cs := []Container{healthy("n8n")[0], {Service: "n8n-worker-1", State: "running", Health: "unhealthy"}}
	err := notHealthy([]config.Resolved{queuedN8N(t, 1)}, cs, true, "health check failed")
	if err == nil || !strings.Contains(err.Error(), "n8n (worker)") {
		t.Errorf("err = %v", err)
	}
}

func TestDefinitionSendsN8NEmailToMailpitOnlyWhenMailpitIsInTheStack(t *testing.T) {
	with := definition(t, "p", spec(t, "mailpit"), spec(t, "postgres"), spec(t, "redis"), queuedN8N(t, 1))
	n := with.Services["n8n"]
	if n.Environment["N8N_EMAIL_MODE"] != "smtp" || n.Environment["N8N_SMTP_HOST"] != "mailpit" || n.Environment["N8N_SMTP_PORT"] != "1025" {
		t.Errorf("env = %v", n.Environment)
	}
	if got := n.Labels[settingsLabel]; !strings.Contains(got, `"mail":true`) {
		t.Errorf("settings label = %q", got)
	}
	if w := with.Services["n8n-worker-1"]; w.Environment["N8N_SMTP_HOST"] != "" {
		t.Errorf("worker env = %v", w.Environment)
	}
	without := definition(t, "p", n8nSpec(t)).Services["n8n"]
	for k := range without.Environment {
		if strings.HasPrefix(k, "N8N_SMTP") || k == "N8N_EMAIL_MODE" {
			t.Errorf("env has %s without mailpit", k)
		}
	}
	if strings.Contains(without.Labels[settingsLabel], `"mail"`) {
		t.Errorf("settings label = %q", without.Labels[settingsLabel])
	}
}

func TestDefinitionKeepsTheMailSettingOfAnN8NAlreadyCreatedWithIt(t *testing.T) {
	sp := n8nSpec(t)
	sp.Mail = true
	if got := definition(t, "p", sp).Services["n8n"].Environment["N8N_SMTP_HOST"]; got != "mailpit" {
		t.Errorf("N8N_SMTP_HOST = %q", got)
	}
}

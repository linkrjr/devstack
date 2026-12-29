package stack

import (
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
)

func activepiecesSpec(t *testing.T) config.Resolved {
	t.Helper()
	sp := spec(t, "activepieces")
	sp.Expose("app", 80)
	return sp
}

func TestDefinitionRunsActivepiecesBehindTheProxyWithNoHostPort(t *testing.T) { // AC2, AC3, AC6, AC11
	svc := definition(t, "p", activepiecesSpec(t)).Services["activepieces"]
	if svc.Image != "activepieces/activepieces:0.95.0" || len(svc.Ports) != 0 {
		t.Errorf("image=%q ports=%v", svc.Image, svc.Ports)
	}
	if svc.Labels["devstack.hosts"] != "activepieces.app.localhost" || svc.Labels["traefik.http.services.p-activepieces-ui.loadbalancer.server.port"] != "80" {
		t.Errorf("labels = %v", svc.Labels)
	}
	for k, want := range map[string]string{
		"AP_FRONTEND_URL":      "http://activepieces.app.localhost",
		"AP_TELEMETRY_ENABLED": "false",
		"AP_DB_TYPE":           "PGLITE",
		"AP_REDIS_TYPE":        "MEMORY",
	} {
		if svc.Environment[k] != want {
			t.Errorf("%s = %q, want %q", k, svc.Environment[k], want)
		}
	}
	if len(svc.Volumes) != 1 || svc.Volumes[0] != "activepieces-data:/root/.activepieces" {
		t.Errorf("volumes = %v", svc.Volumes)
	}
	if !strings.Contains(strings.Join(svc.Healthcheck.Test, " "), "/api/v1/health") {
		t.Errorf("healthcheck = %+v", svc.Healthcheck)
	}
}

func TestDefinitionUsesTheProxyPortInActivepiecesURLWhenItIsNot80(t *testing.T) { // AC3
	sp := spec(t, "activepieces")
	sp.Expose("app", 8080)
	svc := definition(t, "p", sp).Services["activepieces"]
	if got := svc.Environment["AP_FRONTEND_URL"]; got != "http://activepieces.app.localhost:8080" {
		t.Errorf("AP_FRONTEND_URL = %q", got)
	}
}

func TestDefinitionGivesActivepiecesFixedSecretsThatDoNotChangeBetweenRuns(t *testing.T) { // AC12
	a := definition(t, "p", activepiecesSpec(t)).Services["activepieces"].Environment
	b := definition(t, "q", activepiecesSpec(t)).Services["activepieces"].Environment
	if a["AP_ENCRYPTION_KEY"] == "" || a["AP_JWT_SECRET"] == "" || a["AP_ENCRYPTION_KEY"] != b["AP_ENCRYPTION_KEY"] || a["AP_JWT_SECRET"] != b["AP_JWT_SECRET"] {
		t.Errorf("secrets differ or are empty: %v / %v", a, b)
	}
}

func TestDefinitionNeverPutsTheActivepiecesPasswordInTheContainerEnvironmentOrLabels(t *testing.T) {
	sp := activepiecesSpec(t)
	sp.Values.Cred["password"] = "Secret-pass9"
	svc := definition(t, "p", sp).Services["activepieces"]
	for k, v := range svc.Environment {
		if strings.Contains(v, "Secret-pass9") {
			t.Errorf("env %s holds the password", k)
		}
	}
	for k, v := range svc.Labels {
		if strings.Contains(v, "Secret-pass9") {
			t.Errorf("label %s holds the password", k)
		}
	}
	// The recorded settings keep the email, which a later up signs in with.
	if got := svc.Labels[settingsLabel]; !strings.Contains(got, "admin@example.com") || !strings.Contains(got, `"password_set":true`) {
		t.Errorf("settings label = %q", got)
	}
}

func TestNotHealthyHintsAtALongerTimeoutForActivepiecesFirstStart(t *testing.T) {
	err := notHealthy([]config.Resolved{activepiecesSpec(t)}, nil, false, "not healthy within 2m0s")
	for _, want := range []string{"activepieces:", "devstack logs", "--timeout", "migrations"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
}

func TestDefinitionPointsActivepiecesAtTheActivepiecesDatabaseOnPostgresAfterCreatingIt(t *testing.T) { // AC13
	pg := spec(t, "postgres")
	pg.Values.Cred["password"] = "p@ss"
	sp := activepiecesSpec(t)
	sp.Database = "postgres"
	f := definition(t, "p", pg, sp)
	ap := f.Services["activepieces"]
	for k, want := range map[string]string{
		"AP_DB_TYPE": "POSTGRES", "AP_POSTGRES_HOST": "postgres", "AP_POSTGRES_PORT": "5432",
		"AP_POSTGRES_DATABASE": "activepieces", "AP_POSTGRES_USERNAME": "postgres", "AP_POSTGRES_PASSWORD": "p@ss",
		// Without queue mode the queue stays in memory.
		"AP_REDIS_TYPE": "MEMORY",
	} {
		if ap.Environment[k] != want {
			t.Errorf("%s = %q, want %q", k, ap.Environment[k], want)
		}
	}
	if ap.DependsOn["activepieces-db"].Condition != "service_completed_successfully" {
		t.Errorf("depends_on = %v", ap.DependsOn)
	}
	if db := f.Services["activepieces-db"]; db.Image != "postgres:18" {
		t.Errorf("activepieces-db = %+v", db)
	}
}

func queuedActivepieces(t *testing.T, workers int) config.Resolved {
	t.Helper()
	sp := activepiecesSpec(t)
	sp.Database, sp.Queue, sp.Workers = "postgres", true, workers
	return sp
}

func TestDefinitionRunsAnActivepiecesWorkerContainerPerWorkerOnTheSamePostgresAndRedis(t *testing.T) { // AC15, AC16
	f := definition(t, "p", spec(t, "postgres"), spec(t, "redis"), queuedActivepieces(t, 2))
	main := f.Services["activepieces"]
	for k, want := range map[string]string{
		"AP_REDIS_TYPE": "STANDALONE", "AP_REDIS_HOST": "redis", "AP_REDIS_PORT": "6379", "AP_CONTAINER_TYPE": "APP", "AP_DB_TYPE": "POSTGRES",
	} {
		if main.Environment[k] != want {
			t.Errorf("activepieces %s = %q, want %q", k, main.Environment[k], want)
		}
	}
	for _, name := range []string{"activepieces-worker-1", "activepieces-worker-2"} {
		w, ok := f.Services[name]
		if !ok {
			t.Fatalf("no %s in %v", name, f.Services)
		}
		if w.Image != "activepieces/activepieces:0.95.0" || len(w.Ports) != 0 || w.Labels["traefik.enable"] != "" || w.Labels["devstack.service"] != "activepieces" {
			t.Errorf("%s = %+v", name, w)
		}
		for _, k := range []string{"AP_REDIS_TYPE", "AP_REDIS_HOST", "AP_POSTGRES_HOST", "AP_POSTGRES_PASSWORD", "AP_ENCRYPTION_KEY", "AP_JWT_SECRET"} {
			if w.Environment[k] == "" || w.Environment[k] != main.Environment[k] {
				t.Errorf("%s %s = %q, main has %q", name, k, w.Environment[k], main.Environment[k])
			}
		}
		if w.Environment["AP_CONTAINER_TYPE"] != "WORKER" || w.Environment["AP_FRONTEND_URL"] != "http://activepieces" {
			t.Errorf("%s env = %v", name, w.Environment)
		}
		if w.DependsOn["activepieces"].Condition != "service_healthy" {
			t.Errorf("%s depends_on = %v", name, w.DependsOn)
		}
		if len(w.Volumes) != 0 {
			t.Errorf("%s volumes = %v", name, w.Volumes)
		}
	}
	if _, ok := f.Services["activepieces-worker-3"]; ok {
		t.Error("more workers than asked for")
	}
	if got := main.Labels[settingsLabel]; !strings.Contains(got, `"queue":true`) || !strings.Contains(got, `"workers":2`) {
		t.Errorf("settings label = %q", got)
	}
}

func TestDefinitionGivesActivepiecesNoWorkersOutsideQueueMode(t *testing.T) {
	f := definition(t, "p", activepiecesSpec(t))
	if len(f.Services) != 1 {
		t.Errorf("services = %v", f.Services)
	}
	if got := f.Services["activepieces"].Environment["AP_CONTAINER_TYPE"]; got != "" {
		t.Errorf("AP_CONTAINER_TYPE = %q", got)
	}
}

func TestUpFailsBeforeStartingAnythingNamingRedisAndQueueWhenActivepiecesQueueModeHasNoRedis(t *testing.T) { // AC18
	f := &fakeDocker{snapshots: [][]Container{nil, healthy("activepieces")}}
	_, err := up(t, f, time.Second, spec(t, "postgres"), queuedActivepieces(t, 1))
	if err == nil || !strings.Contains(err.Error(), "redis") || !strings.Contains(err.Error(), "queue") {
		t.Fatalf("err = %v, want one naming redis and queue", err)
	}
	if f.upCalls() != 0 || f.callsWith("pull") != 0 {
		t.Errorf("up started something before failing: %v", f.calls)
	}
}

func TestNotHealthyNamesAnUnhealthyActivepiecesWorker(t *testing.T) {
	cs := []Container{healthy("activepieces")[0], {Service: "activepieces-worker-1", State: "running", Health: "unhealthy"}}
	err := notHealthy([]config.Resolved{queuedActivepieces(t, 1)}, cs, true, "health check failed")
	if err == nil || !strings.Contains(err.Error(), "activepieces (worker)") {
		t.Errorf("err = %v", err)
	}
}

func TestDefinitionSendsActivepiecesEmailToMailpitOnlyWhenMailpitIsInTheStack(t *testing.T) { // AC20
	with := definition(t, "p", spec(t, "mailpit"), activepiecesSpec(t))
	ap := with.Services["activepieces"]
	for k, want := range map[string]string{"AP_SMTP_HOST": "mailpit", "AP_SMTP_PORT": "1025"} {
		if ap.Environment[k] != want {
			t.Errorf("%s = %q, want %q", k, ap.Environment[k], want)
		}
	}
	if got := ap.Labels[settingsLabel]; !strings.Contains(got, `"mail":true`) {
		t.Errorf("settings label = %q", got)
	}
	without := definition(t, "p", activepiecesSpec(t)).Services["activepieces"]
	for k := range without.Environment {
		if strings.HasPrefix(k, "AP_SMTP") {
			t.Errorf("env has %s without mailpit", k)
		}
	}
	if strings.Contains(without.Labels[settingsLabel], `"mail"`) {
		t.Errorf("settings label = %q", without.Labels[settingsLabel])
	}
}

func TestDefinitionKeepsTheMailSettingOfAnActivepiecesAlreadyCreatedWithIt(t *testing.T) {
	sp := activepiecesSpec(t)
	sp.Mail = true
	if got := definition(t, "p", sp).Services["activepieces"].Environment["AP_SMTP_HOST"]; got != "mailpit" {
		t.Errorf("AP_SMTP_HOST = %q", got)
	}
}

func TestN8NAndActivepiecesInQueueModeShareRedisWithoutSharingItsDatabase(t *testing.T) { // AC37
	n8n := n8nSpec(t)
	n8n.Database, n8n.Queue, n8n.Workers = "postgres", true, 1
	f := definition(t, "p", spec(t, "postgres"), spec(t, "redis"), n8n, queuedActivepieces(t, 1))
	if got := f.Services["activepieces"].Environment["AP_REDIS_DB"]; got != "1" {
		t.Errorf("AP_REDIS_DB = %q, want 1 (n8n uses 0)", got)
	}
	if f.Services["n8n"].Environment["QUEUE_BULL_REDIS_DB"] != "" {
		t.Errorf("n8n redis db = %q", f.Services["n8n"].Environment["QUEUE_BULL_REDIS_DB"])
	}
	if f.Services["activepieces-worker-1"].Environment["AP_REDIS_DB"] != "1" {
		t.Error("the worker uses another Redis database than the main container")
	}
}

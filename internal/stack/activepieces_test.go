package stack

import (
	"strings"
	"testing"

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

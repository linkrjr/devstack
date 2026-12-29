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

package cli

import (
	"strings"
	"testing"
)

func TestListShowsN8NWithVersionNoHostPortTheProxyHostnameAndADescription(t *testing.T) {
	_, out, _ := run("list")
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || f[0] != "n8n" {
			continue
		}
		if f[1] != "3.7.6" || f[2] != "-" || f[3] != "n8n.<project>.localhost" || len(f) < 5 {
			t.Errorf("n8n line = %q, want version 3.7.6, ports -, host n8n.<project>.localhost and a description", line)
		}
		return
	}
	t.Errorf("list has no n8n line:\n%s", out)
}

func TestEnvPrintsN8NURLWebhookURLAndOwnerLogin(t *testing.T) {
	inProjectWithContainers(t, healthy("n8n"))
	want := "N8N_URL=http://n8n." + label(t) + ".localhost\n" +
		"N8N_WEBHOOK_URL=http://n8n." + label(t) + ".localhost/webhook\n" +
		"N8N_OWNER_EMAIL=admin@example.com\n" +
		"N8N_OWNER_PASSWORD=Devstack-admin1\n"
	if code, out, _ := run("env"); code != 0 || out != want {
		t.Errorf("code=%d out=%q, want %q", code, out, want)
	}
}

func TestEnvPrintsAConfiguredN8NOwner(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t, healthy("n8n")), "services:\n  n8n:\n    credentials:\n      email: me@example.com\n      password: Secret-pass1\n")
	_, out, _ := run("env")
	if !strings.Contains(out, "N8N_OWNER_EMAIL=me@example.com\nN8N_OWNER_PASSWORD=Secret-pass1\n") {
		t.Errorf("out = %q", out)
	}
}

func TestStatusShowsN8NsEditorURLWebhookBaseURLAndOwnerLogin(t *testing.T) {
	inProjectWithContainers(t, healthy("n8n"))
	_, out, _ := run("status")
	url := "http://n8n." + label(t) + ".localhost"
	for _, want := range []string{"n8n (running)", "Editor: " + url + " (admin@example.com / Devstack-admin1)", "Webhook base URL: " + url + "/webhook"} {
		if !strings.Contains(out, want) {
			t.Errorf("status lacks %q:\n%s", want, out)
		}
	}
}

func TestProjectComposeHasTheSameN8NKeysAsEnvWithURLsOnPort80(t *testing.T) {
	f, _ := composeFor(t, healthy("n8n"))
	env := f.Services.App.Environment
	url := "http://n8n." + label(t) + ".localhost"
	for k, want := range map[string]string{
		"N8N_URL": url, "N8N_WEBHOOK_URL": url + "/webhook", "N8N_OWNER_EMAIL": "admin@example.com", "N8N_OWNER_PASSWORD": "Devstack-admin1",
	} {
		if env[k] != want {
			t.Errorf("%s = %q, want %q", k, env[k], want)
		}
	}
}

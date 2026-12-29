package cli

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

func TestListShowsActivepiecesWithVersionNoHostPortTheProxyHostnameAndADescription(t *testing.T) { // AC1
	_, out, _ := run("list")
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) == 0 || f[0] != "activepieces" {
			continue
		}
		if f[1] != "0.95.0" || f[2] != "-" || f[3] != "activepieces.<project>.localhost" || len(f) < 5 {
			t.Errorf("activepieces line = %q, want version 0.95.0, ports -, host activepieces.<project>.localhost and a description", line)
		}
		return
	}
	t.Errorf("list has no activepieces line:\n%s", out)
}

func TestEnvPrintsActivepiecesURLWebhookURLAndAdminLogin(t *testing.T) { // AC31
	inProjectWithContainers(t, healthy("activepieces"))
	want := "ACTIVEPIECES_URL=http://activepieces." + label(t) + ".localhost\n" +
		"ACTIVEPIECES_WEBHOOK_URL=http://activepieces." + label(t) + ".localhost/api/v1/webhooks\n" +
		"ACTIVEPIECES_ADMIN_EMAIL=admin@example.com\n" +
		"ACTIVEPIECES_ADMIN_PASSWORD=Devstack-admin1\n"
	if code, out, _ := run("env"); code != 0 || out != want {
		t.Errorf("code=%d out=%q, want %q", code, out, want)
	}
}

func TestEnvPrintsAConfiguredActivepiecesAdmin(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t, healthy("activepieces")), "services:\n  activepieces:\n    credentials:\n      email: me@example.com\n      password: Secret-pass1!\n")
	_, out, _ := run("env")
	if !strings.Contains(out, "ACTIVEPIECES_ADMIN_EMAIL=me@example.com\nACTIVEPIECES_ADMIN_PASSWORD=Secret-pass1!\n") {
		t.Errorf("out = %q", out)
	}
}

func TestStatusShowsActivepiecesUIURLWebhookBaseURLAndAdminLogin(t *testing.T) { // AC33
	inProjectWithContainers(t, healthy("activepieces"))
	_, out, _ := run("status")
	url := "http://activepieces." + label(t) + ".localhost"
	for _, want := range []string{"activepieces (running)", "UI: " + url + " (admin@example.com / Devstack-admin1)", "Webhook base URL: " + url + "/api/v1/webhooks"} {
		if !strings.Contains(out, want) {
			t.Errorf("status lacks %q:\n%s", want, out)
		}
	}
}

func TestProjectComposeHasTheSameActivepiecesKeysAsEnvWithURLsOnPort80(t *testing.T) { // AC32
	f, _ := composeFor(t, healthy("activepieces"))
	env := f.Services.App.Environment
	url := "http://activepieces." + label(t) + ".localhost"
	for k, want := range map[string]string{
		"ACTIVEPIECES_URL": url, "ACTIVEPIECES_WEBHOOK_URL": url + "/api/v1/webhooks",
		"ACTIVEPIECES_ADMIN_EMAIL": "admin@example.com", "ACTIVEPIECES_ADMIN_PASSWORD": "Devstack-admin1",
	} {
		if env[k] != want {
			t.Errorf("%s = %q, want %q", k, env[k], want)
		}
	}
}

func TestConfigCreateNotesThatActivepiecesOverriddenAdminPasswordIsNotRecorded(t *testing.T) {
	inProjectWithContainers(t, healthy("activepieces"))
	withRecorded(t, map[string]stack.Settings{"activepieces": {Version: "0.95.0", PasswordSet: true}})
	code, out, _ := run("config", "create")
	if code != 0 || !strings.Contains(out, "activepieces: its admin password is not recorded") || !strings.Contains(out, "services.activepieces.credentials.password") {
		t.Errorf("code=%d output:\n%s", code, out)
	}
}

func TestStatusListsActivepiecesWorkersWithTheirStateAndTheQueueMode(t *testing.T) { // AC19, AC33
	inProjectWithContainers(t, healthy("activepieces"), healthy("postgres"), healthy("redis"),
		healthy("activepieces-worker-1"), stack.Container{Service: "activepieces-worker-2", State: "running", Health: "unhealthy"})
	withRecorded(t, map[string]stack.Settings{"activepieces": {Version: "0.95.0", Database: "postgres", Queue: true, Workers: 2}})
	code, out, errOut := run("status")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	for _, want := range []string{"queue mode, 2 worker(s)", "activepieces-worker-1: running", "activepieces-worker-2: unhealthy"} {
		if !strings.Contains(out, want) {
			t.Errorf("status lacks %q:\n%s", want, out)
		}
	}
}

func TestLogsOfActivepiecesFollowTheMainContainerAndEveryWorkerThatExists(t *testing.T) { // AC19
	inProjectWithContainers(t, healthy("activepieces"), healthy("activepieces-worker-1"), healthy("activepieces-worker-2"))
	var got []string
	followLogs = func(_ context.Context, _ string, _ io.Writer, services ...string) error { got = services; return nil }
	if code, _, errOut := run("logs", "activepieces"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if want := []string{"activepieces", "activepieces-worker-1", "activepieces-worker-2"}; !slices.Equal(got, want) {
		t.Errorf("followed %v, want %v", got, want)
	}
}

func activepiecesOf(t *testing.T, call *startCall) config.Resolved {
	t.Helper()
	for _, sp := range call.specs {
		if sp.Service.Name == "activepieces" {
			return sp
		}
	}
	t.Fatalf("activepieces not started: %v", call.names)
	return config.Resolved{}
}

func TestUpSaysActivepiecesEmailsGoToMailpitWhenMailpitIsBeingStartedOrAlreadyRuns(t *testing.T) { // AC20, AC33
	call := inProject(t, "services:\n  mailpit:\n  activepieces:\n")
	_, out, _ := run("up")
	if !activepiecesOf(t, call).Mail || !strings.Contains(out, "Email: sent to Mailpit\n") {
		t.Errorf("mail %v; output:\n%s", activepiecesOf(t, call).Mail, out)
	}
	call = inProject(t, "")
	withContainers(healthy("mailpit"))
	_, out, _ = run("up", "activepieces")
	if !activepiecesOf(t, call).Mail || !strings.Contains(out, "Email: sent to Mailpit\n") {
		t.Errorf("running mailpit: mail %v; output:\n%s", activepiecesOf(t, call).Mail, out)
	}
}

func TestUpSendsNoActivepiecesEmailWhenMailpitIsAbsent(t *testing.T) { // AC20
	call := inProject(t, "")
	withContainers()
	_, out, _ := run("up", "activepieces")
	if activepiecesOf(t, call).Mail || strings.Contains(out, "Email:") {
		t.Errorf("mail %v; output:\n%s", activepiecesOf(t, call).Mail, out)
	}
}

func TestUpShowsTheMailSettingAnExistingActivepiecesWasCreatedWith(t *testing.T) { // AC20
	inProject(t, "")
	withContainers(healthy("activepieces"))
	withRecorded(t, map[string]stack.Settings{"activepieces": {Version: "0.95.0"}})
	// Mailpit starts now, but Activepieces was created without it and keeps sending nothing.
	_, out, _ := run("up", "activepieces", "mailpit")
	if strings.Contains(out, "Email:") {
		t.Errorf("output:\n%s", out)
	}
}

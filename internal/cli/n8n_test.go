package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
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

func queueSettings() map[string]stack.Settings {
	return map[string]stack.Settings{"n8n": {Version: "3.7.6", Database: "postgres", Queue: true, Workers: 2}}
}

func TestStatusListsN8NWorkersWithTheirStateAndTheQueueMode(t *testing.T) {
	inProjectWithContainers(t, healthy("n8n"), healthy("postgres"), healthy("redis"),
		healthy("n8n-worker-1"), stack.Container{Service: "n8n-worker-2", State: "running", Health: "unhealthy"})
	withRecorded(t, queueSettings())
	code, out, errOut := run("status")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	for _, want := range []string{"queue mode, 2 worker(s)", "n8n-worker-1: running", "n8n-worker-2: unhealthy"} {
		if !strings.Contains(out, want) {
			t.Errorf("status lacks %q:\n%s", want, out)
		}
	}
}

func TestStatusShowsNoQueueModeForN8NStartedWithoutIt(t *testing.T) {
	inProjectWithContainers(t, healthy("n8n"))
	withRecorded(t, map[string]stack.Settings{"n8n": {Version: "3.7.6"}})
	_, out, _ := run("status")
	if strings.Contains(out, "queue") || strings.Contains(out, "worker") {
		t.Errorf("status = %s", out)
	}
}

func TestStatusShowsTheQueueModeN8NWasStartedWithWhateverTheConfigFileSays(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("n8n"), healthy("n8n-worker-1"), healthy("postgres"), healthy("redis"))
	writeConfig(t, dir, "services:\n  n8n:\n")
	withRecorded(t, map[string]stack.Settings{"n8n": {Version: "3.7.6", Database: "postgres", Queue: true, Workers: 1}})
	if _, out, _ := run("status"); !strings.Contains(out, "queue mode, 1 worker(s)") {
		t.Errorf("status = %s", out)
	}
}

func TestLogsOfN8NFollowTheMainContainerAndEveryWorkerThatExists(t *testing.T) {
	inProjectWithContainers(t, healthy("n8n"), healthy("n8n-worker-1"), healthy("n8n-worker-2"))
	var got []string
	followLogs = func(_ context.Context, _ string, _ io.Writer, services ...string) error { got = services; return nil }
	if code, _, errOut := run("logs", "n8n"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if want := []string{"n8n", "n8n-worker-1", "n8n-worker-2"}; !slices.Equal(got, want) {
		t.Errorf("followed %v, want %v", got, want)
	}
}

func TestLogsOfN8NNameNoWorkersWhenNoneRun(t *testing.T) {
	inProjectWithContainers(t, healthy("n8n"))
	var got []string
	followLogs = func(_ context.Context, _ string, _ io.Writer, services ...string) error { got = services; return nil }
	run("logs", "n8n")
	if want := []string{"n8n"}; !slices.Equal(got, want) {
		t.Errorf("followed %v, want %v", got, want)
	}
}

func n8nOf(t *testing.T, call *startCall) config.Resolved {
	t.Helper()
	for _, sp := range call.specs {
		if sp.Service.Name == "n8n" {
			return sp
		}
	}
	t.Fatalf("n8n not started: %v", call.names)
	return config.Resolved{}
}

func TestUpSaysN8NEmailsGoToMailpitWhenMailpitIsBeingStartedOrAlreadyRuns(t *testing.T) {
	call := inProject(t, "services:\n  mailpit:\n  n8n:\n")
	_, out, _ := run("up")
	if !n8nOf(t, call).Mail || !strings.Contains(out, "Email: sent to Mailpit\n") {
		t.Errorf("mail %v; output:\n%s", n8nOf(t, call).Mail, out)
	}
	call = inProject(t, "")
	withContainers(healthy("mailpit"))
	_, out, _ = run("up", "n8n")
	if !n8nOf(t, call).Mail || !strings.Contains(out, "Email: sent to Mailpit\n") {
		t.Errorf("running mailpit: mail %v; output:\n%s", n8nOf(t, call).Mail, out)
	}
}

func TestUpSendsNoN8NEmailWhenMailpitIsAbsentOrStopped(t *testing.T) {
	for name, cs := range map[string][]stack.Container{
		"no mailpit":      nil,
		"mailpit stopped": {{Service: "mailpit", State: "exited"}},
	} {
		call := inProject(t, "")
		withContainers(cs...)
		_, out, _ := run("up", "n8n")
		if n8nOf(t, call).Mail || strings.Contains(out, "Email:") {
			t.Errorf("%s: mail %v; output:\n%s", name, n8nOf(t, call).Mail, out)
		}
	}
}

func TestUpShowsTheMailSettingAnExistingN8NWasCreatedWith(t *testing.T) {
	inProject(t, "")
	withContainers(healthy("n8n"))
	withRecorded(t, map[string]stack.Settings{"n8n": {Version: "3.7.6"}})
	// Mailpit starts now, but n8n was created without it and keeps sending nothing.
	_, out, _ := run("up", "n8n", "mailpit")
	if strings.Contains(out, "Email:") {
		t.Errorf("output:\n%s", out)
	}
}

func TestStatusShowsTheEmailLineOfAnN8NCreatedWithMailpitOnly(t *testing.T) {
	inProjectWithContainers(t, healthy("n8n"), healthy("mailpit"))
	withRecorded(t, map[string]stack.Settings{"n8n": {Version: "3.7.6", Mail: true}})
	if _, out, _ := run("status"); !strings.Contains(out, "Email: sent to Mailpit") {
		t.Errorf("status = %q", out)
	}
	withRecorded(t, map[string]stack.Settings{"n8n": {Version: "3.7.6"}})
	if _, out, _ := run("status"); strings.Contains(out, "Email:") {
		t.Errorf("status = %q: n8n was created without mailpit", out)
	}
}

func TestUpFromTheChecklistWithQueueModeTickedStartsN8NInQueueModeWithOneWorker(t *testing.T) {
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"postgres", "redis", "n8n"}, map[string][]string{"database:postgres": {"n8n"}, "queue": {"n8n"}}, nil
	}
	code, out, errOut := run("up")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	n := n8nOf(t, call)
	if !n.Queue || n.Workers != 1 || n.Database != "postgres" || strings.Join(call.names, ",") != "postgres,redis,n8n" {
		t.Errorf("started %v: queue=%v workers=%d database=%q", call.names, n.Queue, n.Workers, n.Database)
	}
	if !strings.Contains(out, "queue mode, 1 worker(s)") {
		t.Errorf("output:\n%s", out)
	}
}

func TestUpFromTheChecklistWithoutQueueModeStartsASingleN8NOnSQLite(t *testing.T) {
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"n8n"}, map[string][]string{"database:sqlite": {"n8n"}}, nil
	}
	_, out, _ := run("up")
	n := n8nOf(t, call)
	if n.Queue || n.Workers != 0 || n.Database != "sqlite" || strings.Contains(out, "queue mode") {
		t.Errorf("queue=%v workers=%d database=%q output:\n%s", n.Queue, n.Workers, n.Database, out)
	}
}

func TestConfigCreateWritesN8NsDatabaseQueueAndWorkersAndCredentialsOnlyWhereTheyDiffer(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("n8n"), healthy("n8n-worker-1"), healthy("n8n-worker-2"), healthy("postgres"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{
		"n8n": {Version: "3.7.6", Database: "postgres", Queue: true, Workers: 2, Credentials: map[string]string{"email": "me@example.com"}},
	})
	if code, _, errOut := run("config", "create"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	want := "services:\n  postgres:\n  redis:\n  n8n:\n    credentials:\n      email: me@example.com\n    database: postgres\n    queue: true\n    workers: 2\n"
	if got := readConfig(t, dir); got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateWritesNoWorkersForTheDefaultOfOneAndNothingForAPlainN8N(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("n8n"), healthy("postgres"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{"n8n": {Version: "3.7.6", Database: "postgres", Queue: true, Workers: 1}})
	run("config", "create")
	if got, want := readConfig(t, dir), "services:\n  postgres:\n  redis:\n  n8n:\n    database: postgres\n    queue: true\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
	dir = inProjectWithContainers(t, healthy("n8n"))
	withRecorded(t, map[string]stack.Settings{"n8n": {Version: "3.7.6", Database: "sqlite"}})
	run("config", "create")
	if got, want := readConfig(t, dir), "services:\n  n8n:\n"; got != want {
		t.Errorf("plain: file = %q, want %q", got, want)
	}
}

func TestConfigCreateKeepsN8NsWorkflowsFolderAndPasswordFromTheExistingFile(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("n8n"))
	if err := os.Mkdir(filepath.Join(dir, "flows"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, dir, "services:\n  n8n:\n    workflows: ./flows\n    credentials:\n      password: Secret-pass1\n")
	withRecorded(t, map[string]stack.Settings{"n8n": {Version: "3.7.6"}})
	if code, _, errOut := run("config", "create", "--force"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	want := "services:\n  n8n:\n    credentials:\n      password: Secret-pass1\n    workflows: ./flows\n"
	if got := readConfig(t, dir); got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateWritesTheWorkflowsFolderN8NWasStartedWith(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("n8n"))
	withRecorded(t, map[string]stack.Settings{"n8n": {Version: "3.7.6", Workflows: "./wf"}})
	run("config", "create")
	if got, want := readConfig(t, dir), "services:\n  n8n:\n    workflows: ./wf\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateNotesThatN8NsOverriddenOwnerPasswordIsNotRecorded(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("n8n"))
	withRecorded(t, map[string]stack.Settings{"n8n": {Version: "3.7.6", PasswordSet: true}})
	code, out, _ := run("config", "create")
	if code != 0 || !strings.Contains(out, "services.n8n.credentials.password") || !strings.Contains(out, "not recorded") {
		t.Errorf("code=%d output:\n%s", code, out)
	}
	if got, want := readConfig(t, dir), "services:\n  n8n:\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateHasNoPasswordNoteWhenN8NKeepsTheDefaultOrTheExistingFileSuppliesIt(t *testing.T) {
	inProjectWithContainers(t, healthy("n8n"))
	withRecorded(t, map[string]stack.Settings{"n8n": {Version: "3.7.6"}})
	if _, out, _ := run("config", "create"); strings.Contains(out, "password") {
		t.Errorf("default password: output:\n%s", out)
	}
	dir := inProjectWithContainers(t, healthy("n8n"))
	writeConfig(t, dir, "services:\n  n8n:\n    credentials:\n      password: Secret-pass1\n")
	withRecorded(t, map[string]stack.Settings{"n8n": {Version: "3.7.6", PasswordSet: true}})
	if _, out, _ := run("config", "create", "--force"); strings.Contains(out, "not recorded") {
		t.Errorf("password from the file: output:\n%s", out)
	}
}

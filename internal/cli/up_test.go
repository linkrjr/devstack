package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

type startCall struct {
	names   []string
	specs   []config.Resolved
	timeout time.Duration
}

// inProject runs in a fresh project folder (with devstack.yaml when cfg is
// not empty) with Docker "available" and stack start recorded, not run.
func inProject(t *testing.T, cfg string) *startCall {
	t.Helper()
	t.Chdir(t.TempDir())
	if cfg != "" {
		if err := os.WriteFile(filepath.Join(".", config.FileName), []byte(cfg), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	call := &startCall{}
	oldDocker, oldStart, oldChoose, oldContainers := checkDocker, startStack, chooseServices, containers
	containers = func(context.Context, string) ([]stack.Container, error) { return nil, nil }
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		t.Fatal("test reached the real chooser; stub chooseServices")
		return nil, nil, nil
	}
	checkDocker = func(context.Context) error { return nil }
	startStack = func(_ context.Context, _ string, specs []config.Resolved, timeout time.Duration, progress io.Writer) error {
		call.specs, call.timeout = specs, timeout
		for _, sp := range specs {
			call.names = append(call.names, sp.Service.Name)
		}
		return nil
	}
	t.Cleanup(func() {
		checkDocker, startStack, chooseServices, containers = oldDocker, oldStart, oldChoose, oldContainers
	})
	return call
}

func TestUpStartsExactlyTheNamedServices(t *testing.T) {
	call := inProject(t, "")
	if code, _, errOut := run("up", "redis", "postgres"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got := strings.Join(call.names, ","); got != "postgres,redis" {
		t.Errorf("started %q, want postgres,redis", got)
	}
}

func TestUpWithoutNamesStartsTheServicesInTheConfigFile(t *testing.T) {
	call := inProject(t, "services:\n  mailpit:\n  vault:\n")
	if code, _, errOut := run("up"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got := strings.Join(call.names, ","); got != "mailpit,vault" {
		t.Errorf("started %q, want mailpit,vault", got)
	}
}

func TestUpNamesOnTheCommandLineWinOverTheConfigFile(t *testing.T) {
	call := inProject(t, "services:\n  mailpit:\n")
	run("up", "redis")
	if got := strings.Join(call.names, ","); got != "redis" {
		t.Errorf("started %q, want only redis", got)
	}
}

func TestUpFailsBeforeStartingAnythingAndListsValidNamesForAnUnknownService(t *testing.T) {
	call := inProject(t, "")
	code, _, errOut := run("up", "postgres", "oracle")
	if code == 0 || call.names != nil || !strings.Contains(errOut, "oracle") || !strings.Contains(errOut, "valid:") {
		t.Errorf("code=%d started=%v stderr=%q", code, call.names, errOut)
	}
}

func TestUpFailsBeforeStartingAnythingWhenTheConfigFileIsInvalid(t *testing.T) {
	call := inProject(t, "services:\n  postgres:\n    colour: red\n")
	code, _, errOut := run("up")
	if code == 0 || call.names != nil || !strings.Contains(errOut, config.FileName) {
		t.Errorf("code=%d started=%v stderr=%q", code, call.names, errOut)
	}
}

func TestUpUsesTheConfigOverridesAndPrintsThemInTheConnectionDetails(t *testing.T) {
	call := inProject(t, "services:\n  postgres:\n    ports: {postgres: 6543}\n    credentials: {password: s3cret}\n")
	code, out, _ := run("up")
	if code != 0 {
		t.Fatal(out)
	}
	if call.specs[0].Values.Port["postgres"] != 6543 {
		t.Errorf("start got port %d, want 6543", call.specs[0].Values.Port["postgres"])
	}
	if !strings.Contains(out, "postgres") || !strings.Contains(out, "localhost:6543") || !strings.Contains(out, "s3cret") {
		t.Errorf("output lacks the overridden connection details:\n%s", out)
	}
}

func TestUpPrintsConnectionDetailsForEveryStartedServiceIncludingWebUIs(t *testing.T) {
	inProject(t, "")
	_, out, _ := run("up", "rabbitmq", "redis")
	for _, want := range []string{"rabbitmq", "amqp://guest:guest@localhost:5672/", "Web UI: http://rabbitmq." + label(t) + ".localhost", "redis://localhost:6379"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestUpPrintsNoConnectionDetailsWhenStartingFails(t *testing.T) {
	inProject(t, "")
	startStack = func(context.Context, string, []config.Resolved, time.Duration, io.Writer) error {
		return errors.New("postgres: not healthy")
	}
	code, out, errOut := run("up", "postgres")
	if code == 0 || strings.Contains(out, "localhost") || !strings.Contains(errOut, "postgres: not healthy") {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}

func TestUpPassesTheTimeoutWithADefaultOf120Seconds(t *testing.T) {
	call := inProject(t, "")
	run("up", "redis")
	if call.timeout != 120*time.Second {
		t.Errorf("default timeout = %v, want 2m0s", call.timeout)
	}
	run("up", "--timeout", "30s", "redis")
	if call.timeout != 30*time.Second {
		t.Errorf("timeout = %v, want 30s", call.timeout)
	}
}

func TestUpWithNoNamesAndNoConfigAsksTheChooserAndStartsWhatItReturns(t *testing.T) {
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"vault"}, nil, nil
	}
	if code, _, errOut := run("up"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got := strings.Join(call.names, ","); got != "vault" {
		t.Errorf("started %q, want vault", got)
	}
}

func TestUpStartsChecklistServicesAsReplicasOnlyWhenTheSubOptionIsTicked(t *testing.T) {
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"postgres", "redis"}, map[string][]string{"replica": {"postgres"}}, nil
	}
	if code, _, errOut := run("up"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	for _, sp := range call.specs {
		if want := sp.Service.Name == "postgres"; sp.Replica != want {
			t.Errorf("%s: Replica=%v, want %v", sp.Service.Name, sp.Replica, want)
		}
	}
}

func TestUpRunsOllamaOnTheHostOnlyWhenTheChecklistSubOptionIsTicked(t *testing.T) {
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"ollama", "redis"}, map[string][]string{"host": {"ollama"}}, nil
	}
	if code, _, errOut := run("up"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	for _, sp := range call.specs {
		if want := sp.Service.Name == "ollama"; sp.Host != want {
			t.Errorf("%s: Host=%v, want %v", sp.Service.Name, sp.Host, want)
		}
	}
}

func TestUpWithNamesOnTheCommandLineStaysSingleNode(t *testing.T) {
	call := inProject(t, "")
	run("up", "postgres")
	if len(call.specs) != 1 || call.specs[0].Replica {
		t.Errorf("specs = %+v, want one single-node postgres", call.specs)
	}
}

func TestUpSaysNothingWasStartedWhenTheChooserReturnsNothing(t *testing.T) {
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) { return nil, nil, nil }
	code, out, _ := run("up")
	if code != 0 || call.names != nil || !strings.Contains(out, "nothing started") {
		t.Errorf("code=%d started=%v stdout=%q", code, call.names, out)
	}
}

func TestUpFailsImmediatelyWhenDockerIsUnavailable(t *testing.T) {
	call := inProject(t, "")
	checkDocker = func(context.Context) error {
		return errors.New("docker is not running: start Docker Desktop, OrbStack or Colima")
	}
	code, _, errOut := run("up", "redis")
	if code == 0 || call.names != nil || !strings.Contains(errOut, "docker is not running") {
		t.Errorf("code=%d started=%v stderr=%q", code, call.names, errOut)
	}
}

func TestUpAcceptsFlagsAfterServiceNames(t *testing.T) {
	call := inProject(t, "")
	code, _, errOut := run("up", "redis", "--timeout", "45s", "postgres")
	if code != 0 || call.timeout != 45*time.Second || strings.Join(call.names, ",") != "postgres,redis" {
		t.Errorf("code=%d timeout=%v started=%v stderr=%q", code, call.timeout, call.names, errOut)
	}
}

func TestUpWithAnEmptyConfigFileSaysTheFileListsNoServices(t *testing.T) {
	call := inProject(t, "services: {}\n")
	code, _, errOut := run("up")
	if code == 0 || call.names != nil || !strings.Contains(errOut, config.FileName+" lists no services") {
		t.Errorf("code=%d started=%v stderr=%q", code, call.names, errOut)
	}
}

func TestUpWhenInterruptedSaysStartedContainersKeepRunningAndHowToStopThem(t *testing.T) {
	inProject(t, "")
	startStack = func(context.Context, string, []config.Resolved, time.Duration, io.Writer) error {
		return context.Canceled
	}
	code, _, errOut := run("up", "redis")
	if code == 0 || strings.Contains(errOut, "context canceled") || !strings.Contains(errOut, "interrupted") || !strings.Contains(errOut, "devstack down") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestUpWithReplicaTrueInTheConfigStartsAReplicaAndPrintsWriterAndReaderURLs(t *testing.T) {
	call := inProject(t, "services:\n  postgres:\n    replica: true\n")
	code, out, errOut := run("up")
	if code != 0 || !call.specs[0].Replica {
		t.Fatalf("code=%d replica=%v stderr=%q", code, call.specs[0].Replica, errOut)
	}
	for _, want := range []string{"Writer URL: postgres://postgres:postgres@localhost:5432/postgres", "Reader URL: postgres://postgres:postgres@localhost:5433/postgres"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestUpWithTheServiceNamedOnTheCommandLineStartsSingleNodeAndPrintsOneURL(t *testing.T) {
	call := inProject(t, "services:\n  postgres:\n    replica: true\n")
	_, out, _ := run("up", "postgres")
	if call.specs[0].Replica || strings.Contains(out, "Reader URL") || !strings.Contains(out, "URL: postgres://") {
		t.Errorf("replica=%v, output:\n%s", call.specs[0].Replica, out)
	}
}

func TestUpFailsBeforeStartingWhenReplicaIsSetOnAServiceWithoutReplication(t *testing.T) {
	call := inProject(t, "services:\n  redis:\n    replica: true\n")
	code, _, errOut := run("up")
	if code == 0 || len(call.names) != 0 || !strings.Contains(errOut, "devstack:") || !strings.Contains(errOut, "redis") {
		t.Errorf("code=%d started=%v stderr=%q", code, call.names, errOut)
	}
}

func TestUpWithHostTrueInTheConfigStartsHostOllamaAndPrintsHostAndContainerURLs(t *testing.T) {
	call := inProject(t, "services:\n  ollama:\n    host: true\n")
	code, out, errOut := run("up")
	if code != 0 || !call.specs[0].Host {
		t.Fatalf("code=%d host=%v stderr=%q", code, call.specs[0].Host, errOut)
	}
	for _, want := range []string{"http://localhost:11434", "http://host.docker.internal:11434", "llama3.2"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestUpFailsBeforeStartingWhenHostIsSetOnAServiceThatIsNotOllama(t *testing.T) {
	call := inProject(t, "services:\n  redis:\n    host: true\n")
	code, _, errOut := run("up")
	if code == 0 || len(call.names) != 0 || !strings.Contains(errOut, "devstack:") || !strings.Contains(errOut, "redis") {
		t.Errorf("code=%d started=%v stderr=%q", code, call.names, errOut)
	}
}

func TestUpAddsPostgresSingleNodeWhenAChecklistServiceKeepsItsDataThere(t *testing.T) {
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"keycloak", "openfga"}, map[string][]string{"database:postgres": {"keycloak"}, "database:sqlite": {"openfga"}}, nil
	}
	if code, _, errOut := run("up"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got := strings.Join(call.names, ","); got != "postgres,keycloak,openfga" {
		t.Fatalf("started %q", got)
	}
	if call.specs[0].Replica || call.specs[1].Database != "postgres" || call.specs[2].Database != "sqlite" {
		t.Errorf("specs = %+v", call.specs)
	}
}

func TestUpUsesTheRunningPostgresAsItIsWhenOnlyAddedForItsData(t *testing.T) {
	call := inProject(t, "services:\n  keycloak:\n    database: postgres\n")
	containers = func(context.Context, string) ([]stack.Container, error) {
		return []stack.Container{{Service: "postgres", State: "running", Health: "healthy"}, {Service: "postgres-reader", State: "running", Health: "healthy"}}, nil
	}
	old := settingsOf
	settingsOf = func(context.Context, string) (map[string]stack.Settings, error) {
		return map[string]stack.Settings{"postgres": {Version: "17", Credentials: map[string]string{"password": "secret"}}}, nil
	}
	t.Cleanup(func() { settingsOf = old })
	if code, _, errOut := run("up"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	pg := call.specs[0]
	if pg.Service.Name != "postgres" || !pg.Replica || pg.Version != "17" || pg.Values.Cred["password"] != "secret" {
		t.Errorf("postgres = %+v; want the running replicated one", pg)
	}
}

func TestUpKeepsAListedPostgresAsTheConfigFileSaysEvenWhenRunning(t *testing.T) {
	call := inProject(t, "services:\n  postgres:\n  keycloak:\n    database: postgres\n")
	containers = func(context.Context, string) ([]stack.Container, error) {
		return []stack.Container{{Service: "postgres", State: "running", Health: "healthy"}, {Service: "postgres-reader", State: "running", Health: "healthy"}}, nil
	}
	if code, _, errOut := run("up"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if call.specs[0].Replica {
		t.Errorf("postgres replicating; the file does not ask for it")
	}
}

func TestUpWithoutNamesPrintsPostgresAsTheMetadataStoreWhenTheConfigFileAsksForIt(t *testing.T) {
	inProject(t, "services:\n  superset:\n    database: postgres\n")
	code, out, errOut := run("up")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if !strings.Contains(out, "Metadata store: postgres") {
		t.Errorf("out = %q", out)
	}
}

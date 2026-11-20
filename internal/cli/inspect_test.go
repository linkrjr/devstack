package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/stack"
)

// inProjectWithContainers runs the test inside a fresh project folder whose stack holds cs.
func inProjectWithContainers(t *testing.T, cs ...stack.Container) string {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	checkDocker = func(context.Context) error { return nil }
	containers = func(context.Context, string) ([]stack.Container, error) { return cs, nil }
	t.Cleanup(func() {
		checkDocker, containers, followLogs = stack.CheckDocker, listContainers, streamLogs
	})
	return dir
}

// withFakeLogs replaces log streaming and the hint writer; called reports whether streaming ran.
func withFakeLogs(t *testing.T) (called *bool, hint *strings.Builder) {
	t.Helper()
	called, hint = new(bool), new(strings.Builder)
	followLogs = func(context.Context, string, io.Writer, ...string) error { *called = true; return nil }
	hintOut = hint
	t.Cleanup(func() { hintOut = os.Stderr })
	return called, hint
}

func healthy(service string) stack.Container {
	return stack.Container{Service: service, State: "running", Health: "healthy"}
}

func writeConfig(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "devstack.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStatusSaysNothingIsRunningWhenTheProjectHasNoContainers(t *testing.T) {
	inProjectWithContainers(t)
	code, out, _ := run("status")
	if code != 0 || !strings.Contains(out, "No services running") {
		t.Errorf("code=%d out=%q", code, out)
	}
}

func TestStatusShowsStateAndConnectionDetailsOfEachService(t *testing.T) {
	inProjectWithContainers(t, healthy("postgres"), healthy("redis"))
	code, out, errOut := run("status")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	for _, want := range []string{"postgres", "running", "postgres://postgres:postgres@localhost:5432/postgres", "redis://localhost:6379"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "rabbitmq") {
		t.Errorf("output lists a service that is not in the project:\n%s", out)
	}
}

func TestStatusMapsContainerStateAndHealthToServiceState(t *testing.T) {
	cases := map[string]stack.Container{
		"running":   {Service: "redis", State: "running", Health: "healthy"},
		"starting":  {Service: "redis", State: "running", Health: "starting"},
		"unhealthy": {Service: "redis", State: "running", Health: "unhealthy"},
		"stopped":   {Service: "redis", State: "exited"},
	}
	for want, c := range cases {
		inProjectWithContainers(t, c)
		_, out, _ := run("status")
		if first := strings.Split(out, "\n")[0]; first != "redis ("+want+")" {
			t.Errorf("%+v: first line = %q, want state %q", c, first, want)
		}
	}
}

func TestStatusReportsAMultiContainerServiceByItsWorstContainer(t *testing.T) {
	inProjectWithContainers(t, healthy("elasticsearch"), healthy("logstash"), stack.Container{Service: "kibana", State: "running", Health: "unhealthy"})
	_, out, _ := run("status")
	if first := strings.Split(out, "\n")[0]; first != "elk (unhealthy)" {
		t.Errorf("first line = %q, want elk unhealthy", first)
	}
}

func TestStatusReportsAMultiContainerServiceWithACreatedContainerAsStarting(t *testing.T) {
	inProjectWithContainers(t,
		stack.Container{Service: "elasticsearch", State: "running", Health: "starting"},
		stack.Container{Service: "logstash", State: "running", Health: "starting"},
		stack.Container{Service: "kibana", State: "created"})
	_, out, _ := run("status")
	if first := strings.Split(out, "\n")[0]; first != "elk (starting)" {
		t.Errorf("first line = %q, want elk starting", first)
	}
}

func TestStatusReportsARestartingContainerAsStarting(t *testing.T) {
	inProjectWithContainers(t, stack.Container{Service: "redis", State: "restarting"})
	_, out, _ := run("status")
	if first := strings.Split(out, "\n")[0]; first != "redis (starting)" {
		t.Errorf("first line = %q, want redis starting", first)
	}
}

func TestStatusReportsAServiceWithSomeContainersStoppedAsUnhealthy(t *testing.T) {
	inProjectWithContainers(t, healthy("elasticsearch"), stack.Container{Service: "logstash", State: "exited"}, healthy("kibana"))
	_, out, _ := run("status")
	if first := strings.Split(out, "\n")[0]; first != "elk (unhealthy)" {
		t.Errorf("first line = %q, want elk unhealthy", first)
	}
}

func TestStatusShowsOverriddenValuesFromTheConfigFile(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("postgres"))
	writeConfig(t, dir, "services:\n  postgres:\n    ports: {postgres: 5999}\n    credentials: {password: s3cret}\n")
	_, out, _ := run("status")
	if !strings.Contains(out, "postgres://postgres:s3cret@localhost:5999/postgres") {
		t.Errorf("overrides missing:\n%s", out)
	}
}

func TestStatusShowsDetailsOfAServiceStartedFromTheCommandLineThatTheConfigDoesNotList(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("redis"))
	writeConfig(t, dir, "services:\n  postgres: {}\n")
	_, out, _ := run("status")
	if !strings.Contains(out, "redis://localhost:6379") || strings.Contains(out, "postgres") {
		t.Errorf("want redis only:\n%s", out)
	}
}

func TestStatusFailsOnAnInvalidConfigFile(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("redis"))
	writeConfig(t, dir, "services: [oops")
	code, _, errOut := run("status")
	if code == 0 || !strings.Contains(errOut, "devstack.yaml") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestStatusFailsWhenTheContainerListCannotBeRead(t *testing.T) {
	inProjectWithContainers(t)
	containers = func(context.Context, string) ([]stack.Container, error) { return nil, errors.New("boom") }
	if code, _, errOut := run("status"); code == 0 || !strings.Contains(errOut, "boom") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestEnvPrintsKeyValueLinesOfEachRunningService(t *testing.T) {
	inProjectWithContainers(t, healthy("postgres"), healthy("redis"))
	code, out, _ := run("env")
	want := "DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres\nREDIS_URL=redis://localhost:6379\n"
	if code != 0 || out != want {
		t.Errorf("code=%d out=%q, want %q", code, out, want)
	}
}

func TestEnvPrintsOllamaHostForOllama(t *testing.T) {
	inProjectWithContainers(t, healthy("ollama"))
	if _, out, _ := run("env"); out != "OLLAMA_HOST=http://ollama."+label(t)+".localhost\n" {
		t.Errorf("out = %q", out)
	}
}

func TestStatusListsTheConfiguredOllamaModels(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("ollama"))
	writeConfig(t, dir, "services:\n  ollama:\n    models: [llama3.2, qwen3]\n")
	if _, out, _ := run("status"); !strings.Contains(out, "  Models: llama3.2, qwen3\n") {
		t.Errorf("out = %q", out)
	}
}

func TestEnvPrintsNothingAndSucceedsWhenNothingIsRunning(t *testing.T) {
	inProjectWithContainers(t, stack.Container{Service: "redis", State: "exited"})
	if code, out, errOut := run("env"); code != 0 || out != "" || errOut != "" {
		t.Errorf("code=%d out=%q stderr=%q", code, out, errOut)
	}
}

func TestEnvPrintsNothingWhenTheProjectHasNoContainers(t *testing.T) {
	inProjectWithContainers(t)
	if code, out, _ := run("env"); code != 0 || out != "" {
		t.Errorf("code=%d out=%q", code, out)
	}
}

func TestEnvShowsOverriddenValuesFromTheConfigFile(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("redis"))
	writeConfig(t, dir, "services:\n  redis:\n    ports: {redis: 6400}\n")
	if _, out, _ := run("env"); out != "REDIS_URL=redis://localhost:6400\n" {
		t.Errorf("out = %q", out)
	}
}

func TestEnvQuotesValuesThatAnEnvFileWouldMisread(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("vault"))
	writeConfig(t, dir, "services:\n  vault:\n    credentials: {token: 'a b#c'}\n")
	if _, out, _ := run("env"); !strings.Contains(out, "VAULT_TOKEN='a b#c'\n") {
		t.Errorf("out = %q", out)
	}
}

func TestEnvQuotesValuesThatContainASingleQuoteWithDoubleQuotes(t *testing.T) {
	if got := envLine("K", `it's $5 "x" \`); got != `K="it's \$5 \"x\" \\"` {
		t.Errorf("got %s", got)
	}
}

func TestLogsFollowsTheContainersOfTheNamedService(t *testing.T) {
	inProjectWithContainers(t, healthy("elasticsearch"))
	var got []string
	followLogs = func(_ context.Context, _ string, _ io.Writer, services ...string) error { got = services; return nil }
	if code, _, errOut := run("logs", "elk"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if want := []string{"elasticsearch", "logstash", "kibana"}; !reflect.DeepEqual(got, want) {
		t.Errorf("followed %v, want %v", got, want)
	}
}

func TestLogsWithNoNameFollowsTheWholeProject(t *testing.T) {
	inProjectWithContainers(t, healthy("redis"))
	called, got := false, []string{"x"}
	followLogs = func(_ context.Context, _ string, _ io.Writer, services ...string) error {
		called, got = true, services
		return nil
	}
	if code, _, _ := run("logs"); code != 0 || !called || len(got) != 0 {
		t.Errorf("code=%d called=%v services=%v", code, called, got)
	}
}

func TestLogsFailsListingValidNamesWhenAServiceIsUnknown(t *testing.T) {
	inProjectWithContainers(t)
	called := false
	followLogs = func(context.Context, string, io.Writer, ...string) error { called = true; return nil }
	code, _, errOut := run("logs", "postgress")
	if code == 0 || called || !strings.Contains(errOut, "postgress") || !strings.Contains(errOut, "valid: floci, postgres") {
		t.Errorf("code=%d called=%v stderr=%q", code, called, errOut)
	}
}

func TestLogsExitsCleanlyWhenInterrupted(t *testing.T) {
	inProjectWithContainers(t, healthy("redis"))
	followLogs = func(ctx context.Context, _ string, _ io.Writer, _ ...string) error {
		p, _ := os.FindProcess(os.Getpid())
		p.Signal(os.Interrupt)
		<-ctx.Done()
		return errors.New("exit status 255")
	}
	if code, _, errOut := run("logs"); code != 0 || errOut != "" {
		t.Errorf("code=%d stderr=%q, want a clean exit", code, errOut)
	}
}

func TestLogsHintsAndExitsCleanlyWhenTheNamedServiceHasNoContainers(t *testing.T) {
	inProjectWithContainers(t, healthy("redis"))
	called, hint := withFakeLogs(t)
	if code, out, errOut := run("logs", "vault"); code != 0 || out != "" || errOut != "" {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
	if *called || !strings.Contains(hint.String(), "No containers for vault in this project; start it with `devstack up vault`") {
		t.Errorf("called=%v hint=%q", *called, hint.String())
	}
}

func TestLogsHintsAndExitsCleanlyWhenTheProjectHasNoContainers(t *testing.T) {
	inProjectWithContainers(t)
	called, hint := withFakeLogs(t)
	if code, _, _ := run("logs"); code != 0 || *called || !strings.Contains(hint.String(), "No containers in this project; start services with `devstack up`") {
		t.Errorf("code=%d called=%v hint=%q", code, *called, hint.String())
	}
}

func TestStatusAndEnvRejectUnexpectedArguments(t *testing.T) {
	for _, args := range [][]string{{"status", "extra"}, {"env", "--foo"}} {
		inProjectWithContainers(t, healthy("redis"))
		code, out, errOut := run(args...)
		if code == 0 || out != "" || !strings.Contains(errOut, "usage: devstack "+args[0]) {
			t.Errorf("%v: code=%d stdout=%q stderr=%q", args, code, out, errOut)
		}
	}
}

func TestLogsFailsWhenDockerIsUnavailable(t *testing.T) {
	inProjectWithContainers(t)
	checkDocker = func(context.Context) error { return errors.New("docker is not running") }
	if code, _, errOut := run("logs"); code == 0 || !strings.Contains(errOut, "docker is not running") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestStatusShowsWriterAndReaderURLsWhenTheProjectRunsAReader(t *testing.T) {
	inProjectWithContainers(t, healthy("postgres"), healthy("postgres-reader"))
	_, out, _ := run("status")
	for _, want := range []string{"postgres (running)", "Writer URL: postgres://postgres:postgres@localhost:5432/postgres", "Reader URL: postgres://postgres:postgres@localhost:5433/postgres"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestStatusShowsASingleURLWhenTheProjectRunsNoReader(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("postgres"))
	writeConfig(t, dir, "services:\n  postgres:\n    replica: true\n")
	_, out, _ := run("status")
	if strings.Contains(out, "Reader URL") {
		t.Errorf("status shows a reader that is not running:\n%s", out)
	}
}

func TestStatusShowsTheWorseStateOfWriterAndReader(t *testing.T) {
	inProjectWithContainers(t, healthy("postgres"), stack.Container{Service: "postgres-reader", State: "running", Health: "unhealthy"})
	_, out, _ := run("status")
	if first := strings.Split(out, "\n")[0]; first != "postgres (unhealthy)" {
		t.Errorf("first line = %q, want postgres (unhealthy)", first)
	}
}

func TestStatusReportsAStoppedReaderNextToARunningWriterAsUnhealthy(t *testing.T) {
	inProjectWithContainers(t, healthy("postgres"), stack.Container{Service: "postgres-reader", State: "exited"})
	_, out, _ := run("status")
	if first := strings.Split(out, "\n")[0]; first != "postgres (unhealthy)" {
		t.Errorf("first line = %q, want postgres (unhealthy)", first)
	}
}

func TestEnvAddsTheReaderURLWhenTheProjectRunsAReader(t *testing.T) {
	inProjectWithContainers(t, healthy("postgres"), healthy("postgres-reader"))
	_, out, _ := run("env")
	want := "DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres\nDATABASE_READER_URL=postgres://postgres:postgres@localhost:5433/postgres\n"
	if out != want {
		t.Errorf("env = %q, want %q", out, want)
	}
}

func TestEnvPrintsOnlyTheWriterURLWhenTheProjectRunsNoReader(t *testing.T) {
	inProjectWithContainers(t, healthy("postgres"))
	_, out, _ := run("env")
	if strings.Contains(out, "DATABASE_READER_URL") {
		t.Errorf("env has a reader key without a reader:\n%s", out)
	}
}

func TestLogsFollowsWriterAndReaderOfAReplicatingService(t *testing.T) {
	inProjectWithContainers(t, healthy("postgres"), healthy("postgres-reader"))
	var got []string
	followLogs = func(_ context.Context, _ string, _ io.Writer, services ...string) error { got = services; return nil }
	if code, _, errOut := run("logs", "postgres"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if want := []string{"postgres", "postgres-reader"}; !reflect.DeepEqual(got, want) {
		t.Errorf("followed %v, want %v", got, want)
	}
}

const hostOllamaConfig = "services:\n  ollama:\n    host: true\n"

// withHostOllama makes the host Ollama answer (or not) on any port.
func withHostOllama(t *testing.T, up bool) {
	t.Helper()
	hostOllamaReachable = func(context.Context, int) bool { return up }
	t.Cleanup(func() { hostOllamaReachable = stack.HostOllamaReachable })
}

func TestStatusShowsHostOllamaAsRunningHostBackedWhenTheHostAnswers(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t), hostOllamaConfig)
	withHostOllama(t, true)
	code, out, errOut := run("status")
	if code != 0 || !strings.Contains(out, "ollama (running, host)") || !strings.Contains(out, "http://host.docker.internal:11434") {
		t.Errorf("code=%d out=%q stderr=%q", code, out, errOut)
	}
}

func TestStatusShowsHostOllamaAsUnreachableWhenTheHostDoesNotAnswer(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t), hostOllamaConfig)
	withHostOllama(t, false)
	if code, out, _ := run("status"); code != 0 || !strings.Contains(out, "ollama (unreachable, host)") {
		t.Errorf("code=%d out=%q", code, out)
	}
}

func TestStatusProbesTheHostOllamaOnItsConfiguredAPIPort(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t), "services:\n  ollama:\n    host: true\n    ports:\n      api: 12000\n")
	var probed int
	hostOllamaReachable = func(_ context.Context, port int) bool { probed = port; return true }
	t.Cleanup(func() { hostOllamaReachable = stack.HostOllamaReachable })
	run("status")
	if probed != 12000 {
		t.Errorf("probed port %d, want 12000", probed)
	}
}

func TestStatusListsHostOllamaNextToTheProjectsContainers(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t, healthy("redis")), hostOllamaConfig)
	withHostOllama(t, true)
	_, out, _ := run("status")
	if !strings.Contains(out, "redis (running)") || !strings.Contains(out, "ollama (running, host)") {
		t.Errorf("out = %q, want redis and host ollama", out)
	}
}

func TestStatusShowsARunningOllamaContainerInsteadOfHostWhenTheConfigRunsOllamaOnTheHost(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t, healthy("ollama")), hostOllamaConfig)
	withHostOllama(t, false)
	if _, out, _ := run("status"); !strings.Contains(out, "ollama (running)") || strings.Contains(out, "host)") || strings.Count(out, "ollama (") != 1 {
		t.Errorf("out = %q, want one container-backed ollama", out)
	}
}

func TestEnvPrintsOllamaHostFromTheRunningContainerWhenTheConfigRunsOllamaOnTheHost(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t, healthy("ollama")), "services:\n  ollama:\n    host: true\n    ports:\n      api: 12000\n")
	withHostOllama(t, false)
	if _, out, _ := run("env"); out != "OLLAMA_HOST=http://ollama."+label(t)+".localhost\n" {
		t.Errorf("out = %q", out)
	}
}

func TestStatusSaysNothingIsRunningWhenTheConfigIsBrokenAndTheProjectHasNoContainers(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t), "services: [\n")
	code, out, errOut := run("status")
	if code != 0 || !strings.Contains(out, "No services running") {
		t.Errorf("code=%d out=%q stderr=%q", code, out, errOut)
	}
}

func TestEnvPrintsNothingWhenTheConfigIsBrokenAndTheProjectHasNoContainers(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t), "services:\n  redis:\n    host: true\n")
	code, out, errOut := run("env")
	if code != 0 || out != "" {
		t.Errorf("code=%d out=%q stderr=%q", code, out, errOut)
	}
}

func TestStatusFailsWhenTheConfigIsBrokenAndTheProjectHasContainers(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t, healthy("redis")), "services:\n  redis:\n    host: true\n")
	if code, _, errOut := run("status"); code == 0 || !strings.Contains(errOut, "host is not supported") {
		t.Errorf("code=%d stderr=%q, want the config error", code, errOut)
	}
}

func TestEnvPrintsOllamaHostForHostOllamaOnItsAPIPort(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t), "services:\n  ollama:\n    host: true\n    ports:\n      api: 12000\n")
	withHostOllama(t, true)
	if code, out, _ := run("env"); code != 0 || out != "OLLAMA_HOST=http://localhost:12000\n" {
		t.Errorf("code=%d out=%q", code, out)
	}
}

func TestEnvPrintsOllamaHostForHostOllamaEvenWhenTheHostDoesNotAnswer(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t), hostOllamaConfig)
	withHostOllama(t, false)
	if _, out, _ := run("env"); out != "OLLAMA_HOST=http://localhost:11434\n" {
		t.Errorf("out = %q", out)
	}
}

func TestServiceStatesIgnoresAOneShotThatFinishedButNotOneThatFailed(t *testing.T) {
	cs := []stack.Container{
		{Service: "keycloak", State: "running", Health: "healthy"},
		{Service: "keycloak-db", State: "exited", ExitCode: 0},
		{Service: "openfga", State: "created"},
		{Service: "openfga-migrate", State: "exited", ExitCode: 1},
	}
	got := serviceStates(cs)
	if got["keycloak"] != "running" || got["openfga"] != "unhealthy" {
		t.Errorf("states = %v", got)
	}
}

func TestEnvPrintsSupersetURLAndAdminLogin(t *testing.T) {
	inProjectWithContainers(t, healthy("superset"))
	want := "SUPERSET_URL=http://superset." + label(t) + ".localhost\nSUPERSET_ADMIN=admin\nSUPERSET_ADMIN_PASSWORD=admin\n"
	if code, out, _ := run("env"); code != 0 || out != want {
		t.Errorf("code=%d out=%q, want %q", code, out, want)
	}
}

func TestEnvPrintsTheConfiguredSupersetAdmin(t *testing.T) {
	writeConfig(t, inProjectWithContainers(t, healthy("superset")), "services:\n  superset:\n    credentials:\n      user: u\n      password: p\n")
	if _, out, _ := run("env"); !strings.Contains(out, "SUPERSET_ADMIN=u\nSUPERSET_ADMIN_PASSWORD=p\n") {
		t.Errorf("out = %q", out)
	}
}

func TestStatusShowsSupersetsURLAndMetadataStore(t *testing.T) {
	inProjectWithContainers(t, healthy("superset"), stack.Container{Service: "superset-init", State: "exited", ExitCode: 0})
	_, out, _ := run("status")
	if !strings.Contains(out, "http://superset."+label(t)+".localhost") || !strings.Contains(out, "sqlite") || strings.Contains(out, "superset-init") {
		t.Errorf("out = %q", out)
	}
}

func TestStatusShowsTheMetadataStoreSupersetWasStartedWith(t *testing.T) {
	inProjectWithContainers(t, healthy("superset"), healthy("postgres"))
	withRecorded(t, map[string]stack.Settings{"superset": {Version: "6.1.0", Database: "postgres"}})
	_, out, _ := run("status")
	if !strings.Contains(out, "Metadata store: postgres") || strings.Contains(out, "Metadata store: sqlite") {
		t.Errorf("out = %q", out)
	}
}

func TestStatusShowsTheMetadataStoreSupersetWasStartedWithWhenTheConfigFileSaysNothing(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("superset"), healthy("postgres"))
	writeConfig(t, dir, "services:\n  superset:\n")
	withRecorded(t, map[string]stack.Settings{"superset": {Version: "6.1.0", Database: "postgres"}})
	_, out, _ := run("status")
	if !strings.Contains(out, "Metadata store: postgres") {
		t.Errorf("out = %q", out)
	}
}

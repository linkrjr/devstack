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

// inProject runs the test inside a fresh project folder whose stack holds cs.
func inProject(t *testing.T, cs ...stack.Container) string {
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
	inProject(t)
	code, out, _ := run("status")
	if code != 0 || !strings.Contains(out, "No services running") {
		t.Errorf("code=%d out=%q", code, out)
	}
}

func TestStatusShowsStateAndConnectionDetailsOfEachService(t *testing.T) {
	inProject(t, healthy("postgres"), healthy("redis"))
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
		inProject(t, c)
		_, out, _ := run("status")
		if first := strings.Split(out, "\n")[0]; first != "redis ("+want+")" {
			t.Errorf("%+v: first line = %q, want state %q", c, first, want)
		}
	}
}

func TestStatusReportsAMultiContainerServiceByItsWorstContainer(t *testing.T) {
	inProject(t, healthy("elasticsearch"), healthy("logstash"), stack.Container{Service: "kibana", State: "running", Health: "unhealthy"})
	_, out, _ := run("status")
	if first := strings.Split(out, "\n")[0]; first != "elk (unhealthy)" {
		t.Errorf("first line = %q, want elk unhealthy", first)
	}
}

func TestStatusReportsAServiceWithSomeContainersStoppedAsUnhealthy(t *testing.T) {
	inProject(t, healthy("elasticsearch"), stack.Container{Service: "logstash", State: "exited"}, healthy("kibana"))
	_, out, _ := run("status")
	if first := strings.Split(out, "\n")[0]; first != "elk (unhealthy)" {
		t.Errorf("first line = %q, want elk unhealthy", first)
	}
}

func TestStatusShowsOverriddenValuesFromTheConfigFile(t *testing.T) {
	dir := inProject(t, healthy("postgres"))
	writeConfig(t, dir, "services:\n  postgres:\n    ports: {postgres: 5999}\n    credentials: {password: s3cret}\n")
	_, out, _ := run("status")
	if !strings.Contains(out, "postgres://postgres:s3cret@localhost:5999/postgres") {
		t.Errorf("overrides missing:\n%s", out)
	}
}

func TestStatusShowsDetailsOfAServiceStartedFromTheCommandLineThatTheConfigDoesNotList(t *testing.T) {
	dir := inProject(t, healthy("redis"))
	writeConfig(t, dir, "services:\n  postgres: {}\n")
	_, out, _ := run("status")
	if !strings.Contains(out, "redis://localhost:6379") || strings.Contains(out, "postgres") {
		t.Errorf("want redis only:\n%s", out)
	}
}

func TestStatusFailsOnAnInvalidConfigFile(t *testing.T) {
	dir := inProject(t, healthy("redis"))
	writeConfig(t, dir, "services: [oops")
	code, _, errOut := run("status")
	if code == 0 || !strings.Contains(errOut, "devstack.yaml") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestStatusFailsWhenTheContainerListCannotBeRead(t *testing.T) {
	inProject(t)
	containers = func(context.Context, string) ([]stack.Container, error) { return nil, errors.New("boom") }
	if code, _, errOut := run("status"); code == 0 || !strings.Contains(errOut, "boom") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestEnvPrintsKeyValueLinesOfEachRunningService(t *testing.T) {
	inProject(t, healthy("postgres"), healthy("redis"))
	code, out, _ := run("env")
	want := "DATABASE_URL=postgres://postgres:postgres@localhost:5432/postgres\nREDIS_URL=redis://localhost:6379\n"
	if code != 0 || out != want {
		t.Errorf("code=%d out=%q, want %q", code, out, want)
	}
}

func TestEnvPrintsNothingAndSucceedsWhenNothingIsRunning(t *testing.T) {
	inProject(t, stack.Container{Service: "redis", State: "exited"})
	if code, out, errOut := run("env"); code != 0 || out != "" || errOut != "" {
		t.Errorf("code=%d out=%q stderr=%q", code, out, errOut)
	}
}

func TestEnvPrintsNothingWhenTheProjectHasNoContainers(t *testing.T) {
	inProject(t)
	if code, out, _ := run("env"); code != 0 || out != "" {
		t.Errorf("code=%d out=%q", code, out)
	}
}

func TestEnvShowsOverriddenValuesFromTheConfigFile(t *testing.T) {
	dir := inProject(t, healthy("redis"))
	writeConfig(t, dir, "services:\n  redis:\n    ports: {redis: 6400}\n")
	if _, out, _ := run("env"); out != "REDIS_URL=redis://localhost:6400\n" {
		t.Errorf("out = %q", out)
	}
}

func TestEnvQuotesValuesThatAnEnvFileWouldMisread(t *testing.T) {
	dir := inProject(t, healthy("vault"))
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
	inProject(t)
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
	inProject(t)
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
	inProject(t)
	called := false
	followLogs = func(context.Context, string, io.Writer, ...string) error { called = true; return nil }
	code, _, errOut := run("logs", "postgress")
	if code == 0 || called || !strings.Contains(errOut, "postgress") || !strings.Contains(errOut, "valid: floci-aws, postgres") {
		t.Errorf("code=%d called=%v stderr=%q", code, called, errOut)
	}
}

func TestLogsFailsWhenDockerIsUnavailable(t *testing.T) {
	inProject(t)
	checkDocker = func(context.Context) error { return errors.New("docker is not running") }
	if code, _, errOut := run("logs"); code == 0 || !strings.Contains(errOut, "docker is not running") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

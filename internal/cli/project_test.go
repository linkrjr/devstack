package cli

import (
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/linkrjr/infrastructure/internal/stack"
)

type appCompose struct {
	Services struct {
		App struct {
			Build       string            `yaml:"build"`
			ExtraHosts  []string          `yaml:"extra_hosts"`
			Environment map[string]string `yaml:"environment"`
		} `yaml:"app"`
	} `yaml:"services"`
	Networks map[string]struct {
		Name     string `yaml:"name"`
		External bool   `yaml:"external"`
	} `yaml:"networks"`
}

func composeFor(t *testing.T, cs ...stack.Container) (appCompose, string) {
	t.Helper()
	dir := inProjectWithContainers(t, cs...)
	code, out, errOut := run("project", "compose")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	var f appCompose
	if err := yaml.Unmarshal([]byte(out), &f); err != nil {
		t.Fatalf("output is not YAML: %v\n%s", err, out)
	}
	if want := stack.ProjectName(dir) + "_default"; f.Networks["default"].Name != want {
		t.Errorf("network name = %q, want %q", f.Networks["default"].Name, want)
	}
	return f, out
}

func TestProjectComposeDefinesOneAppServiceBuiltFromHereOnTheStackNetwork(t *testing.T) {
	f, _ := composeFor(t, healthy("redis"))
	if f.Services.App.Build != "." {
		t.Errorf("build = %q, want .", f.Services.App.Build)
	}
	if !f.Networks["default"].External {
		t.Error("default network is not external")
	}
	if len(f.Services.App.ExtraHosts) != 1 || f.Services.App.ExtraHosts[0] != "host.docker.internal:host-gateway" {
		t.Errorf("extra_hosts = %v", f.Services.App.ExtraHosts)
	}
}

func TestProjectComposeEnvironmentReachesServicesByContainerNameAndPort(t *testing.T) {
	f, _ := composeFor(t, healthy("redis"), healthy("postgres"), healthy("kafka"))
	want := map[string]string{
		"REDIS_URL":     "redis://redis:6379",
		"DATABASE_URL":  "postgres://postgres:postgres@postgres:5432/postgres",
		"KAFKA_BROKERS": "kafka:19092",
	}
	for k, v := range want {
		if got := f.Services.App.Environment[k]; got != v {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
}

func TestProjectComposeHasTheSameKeysAsEnv(t *testing.T) {
	cs := []stack.Container{healthy("elasticsearch"), healthy("logstash"), healthy("kibana"), healthy("mailpit")}
	f, _ := composeFor(t, cs...)
	_, envOut, _ := run("env")
	for _, line := range strings.Split(strings.TrimSpace(envOut), "\n") {
		key, _, _ := strings.Cut(line, "=")
		if _, ok := f.Services.App.Environment[key]; !ok {
			t.Errorf("environment lacks %s printed by env", key)
		}
	}
	if len(f.Services.App.Environment) != len(strings.Split(strings.TrimSpace(envOut), "\n")) {
		t.Errorf("environment has %d keys, env prints another count", len(f.Services.App.Environment))
	}
}

func TestProjectComposeUsesTheReaderHostnameWhenTheServiceReplicates(t *testing.T) {
	f, _ := composeFor(t, healthy("postgres"), healthy("postgres-reader"))
	if got := f.Services.App.Environment["DATABASE_READER_URL"]; got != "postgres://postgres:postgres@postgres-reader:5432/postgres" {
		t.Errorf("DATABASE_READER_URL = %q", got)
	}
}

func TestProjectComposeKeepsCredentialsFromTheConfigFile(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("postgres"))
	writeConfig(t, dir, "services:\n  postgres:\n    credentials:\n      password: s3cret\n")
	_, out, _ := run("project", "compose")
	if !strings.Contains(out, "postgres://postgres:s3cret@postgres:5432/postgres") {
		t.Errorf("output lacks the configured password:\n%s", out)
	}
}

func TestProjectComposeEscapesDollarSignsSoComposeDoesNotInterpolateThem(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("vault"))
	writeConfig(t, dir, "services:\n  vault:\n    credentials:\n      token: a$b\n")
	_, out, _ := run("project", "compose")
	if !strings.Contains(out, `VAULT_TOKEN: "a$$b"`) {
		t.Errorf("output lacks the escaped token:\n%s", out)
	}
}

func TestProjectComposeLeavesOutStoppedServices(t *testing.T) {
	f, _ := composeFor(t, healthy("redis"), stack.Container{Service: "postgres", State: "exited"})
	if _, ok := f.Services.App.Environment["DATABASE_URL"]; ok {
		t.Error("environment holds a stopped service")
	}
}

func TestProjectComposeFailsWithAHintWhenNothingIsInTheProject(t *testing.T) {
	inProjectWithContainers(t)
	code, out, errOut := run("project", "compose")
	if code == 0 || out != "" || !strings.Contains(errOut, "devstack:") || !strings.Contains(errOut, "devstack up") {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}

func TestProjectComposeFailsWithAHintWhenOnlyStoppedServicesAreInTheProject(t *testing.T) {
	inProjectWithContainers(t, stack.Container{Service: "redis", State: "exited"})
	code, out, errOut := run("project", "compose")
	if code == 0 || out != "" || !strings.Contains(errOut, "devstack up") {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}

func TestProjectComposeFailsWithAHintWhenOnlyHostOllamaIsInTheProject(t *testing.T) {
	dir := inProjectWithContainers(t)
	writeConfig(t, dir, hostOllamaConfig)
	withHostOllama(t, true)
	code, out, errOut := run("project", "compose")
	if code == 0 || out != "" || !strings.Contains(errOut, "devstack up") {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}

func TestProjectComposeKeepsAmpersandsReadable(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("postgres"))
	writeConfig(t, dir, "services:\n  postgres:\n    credentials:\n      password: a&b\n")
	if _, out, _ := run("project", "compose"); !strings.Contains(out, "a&b") {
		t.Errorf("output escapes the ampersand:\n%s", out)
	}
}

func TestProjectComposeRejectsUnknownSubcommands(t *testing.T) {
	inProjectWithContainers(t)
	if code, _, errOut := run("project", "nope"); code == 0 || !strings.Contains(errOut, "usage: devstack project compose") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestProjectComposeReachesHostOllamaThroughHostDockerInternal(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("redis"))
	writeConfig(t, dir, "services:\n  redis:\n  ollama:\n    host: true\n    ports:\n      api: 11500\n")
	withHostOllama(t, true)
	_, out, errOut := run("project", "compose")
	if !strings.Contains(out, `OLLAMA_HOST: "http://host.docker.internal:11500"`) {
		t.Errorf("output lacks the host Ollama URL:\n%s\nstderr=%q", out, errOut)
	}
}

func TestProjectComposeKeepsAContainerOllamaOnItsContainerNameEvenWhenTheFileSaysHost(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("ollama"))
	writeConfig(t, dir, hostOllamaConfig)
	withHostOllama(t, true)
	if _, out, _ := run("project", "compose"); !strings.Contains(out, `OLLAMA_HOST: "http://ollama.`+label(t)+`.localhost"`) {
		t.Errorf("output lacks the container Ollama URL:\n%s", out)
	}
}

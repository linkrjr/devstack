package cli

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// withRecorded makes the project's containers carry the given settings and its ollama hold models.
func withRecorded(t *testing.T, recorded map[string]stack.Settings, models ...string) {
	t.Helper()
	settingsOf = func(context.Context, string) (map[string]stack.Settings, error) { return recorded, nil }
	listModels = func(context.Context, string, config.Resolved) ([]stack.Model, error) {
		var ms []stack.Model
		for _, m := range models {
			ms = append(ms, stack.Model{Name: m})
		}
		return ms, nil
	}
	t.Cleanup(func() { settingsOf, listModels = realSettings, realListModels })
}

func readConfig(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, config.FileName))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestConfigCreateWritesEveryServiceThatHasAContainerAndSkipsStoppedOnes(t *testing.T) {
	dir := inProjectWithContainers(t,
		healthy("redis"),
		stack.Container{Service: "postgres", State: "running", Health: "starting"},
		stack.Container{Service: "mailpit", State: "running", Health: "unhealthy"},
		stack.Container{Service: "vault", State: "exited"})
	withRecorded(t, nil)
	code, out, errOut := run("config", "create")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got, want := readConfig(t, dir), "services:\n  postgres:\n  redis:\n  mailpit:\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
	if !strings.Contains(out, filepath.Join(dir, "devstack.yaml")) || !strings.Contains(out, "postgres, redis, mailpit") {
		t.Errorf("out = %q, want the path and the services", out)
	}
}

func TestConfigCreateListsTheRecordedSettingsThatDifferFromTheDefaults(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("postgres"))
	withRecorded(t, map[string]stack.Settings{"postgres": {
		Version:     "16",
		Ports:       map[string]int{"postgres": 5433},
		Credentials: map[string]string{"user": "postgres", "password": "secret"},
	}})
	if code, _, errOut := run("config", "create"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	want := "services:\n  postgres:\n    version: \"16\"\n    ports:\n      postgres: 5433\n    credentials:\n      password: secret\n"
	if got := readConfig(t, dir); got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateSetsReplicaForAServiceThatRunsAReader(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("postgres"), healthy("postgres-reader"), healthy("mysql"))
	withRecorded(t, nil)
	if code, _, errOut := run("config", "create"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got, want := readConfig(t, dir), "services:\n  postgres:\n    replica: true\n  mysql:\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateListsTheModelsCurrentlyInOllama(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("ollama"))
	withRecorded(t, nil, "llama3.2:latest", "all-minilm:latest")
	if code, _, errOut := run("config", "create"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	want := "services:\n  ollama:\n    models:\n      - llama3.2:latest\n      - all-minilm:latest\n"
	if got := readConfig(t, dir); got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateKeepsTheConfiguredModelsWithoutListingThemWhenOllamaIsNotRunningYet(t *testing.T) {
	dir := inProjectWithContainers(t, stack.Container{Service: "ollama", State: "running", Health: "starting"})
	writeConfig(t, dir, "services:\n  ollama:\n    models: [qwen3]\n")
	withRecorded(t, nil, "listed:latest")
	if code, _, errOut := run("config", "create", "--force"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got, want := readConfig(t, dir), "services:\n  ollama:\n    models:\n      - qwen3\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateSetsHostTrueAndListsTheHostModelsWhenTheFileSetsItAndTheHostOllamaAnswers(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("redis"))
	writeConfig(t, dir, "services:\n  ollama:\n    host: true\n    ports:\n      api: 12000\n")
	withRecorded(t, nil, "llama3.2:latest")
	withHostOllama(t, true)
	if code, _, errOut := run("config", "create", "--force"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	want := "services:\n  redis:\n  ollama:\n    ports:\n      api: 12000\n    host: true\n    models:\n      - llama3.2:latest\n"
	if got := readConfig(t, dir); got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateLeavesOutHostOllamaWhenItDoesNotAnswer(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("redis"))
	writeConfig(t, dir, hostOllamaConfig)
	withRecorded(t, nil, "llama3.2:latest")
	withHostOllama(t, false)
	if code, _, errOut := run("config", "create", "--force"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got, want := readConfig(t, dir), "services:\n  redis:\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreatePrefersARunningOllamaContainerOverHostTrue(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("ollama"))
	writeConfig(t, dir, hostOllamaConfig)
	withRecorded(t, nil, "llama3.2:latest")
	withHostOllama(t, true)
	if code, _, errOut := run("config", "create", "--force"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	want := "services:\n  ollama:\n    models:\n      - llama3.2:latest\n"
	if got := readConfig(t, dir); got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateUsesTheOverridesOfDevstackYamlForContainersThatRecordedNoSettings(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("redis"))
	writeConfig(t, dir, "services:\n  redis:\n    ports:\n      redis: 6380\n")
	withRecorded(t, nil)
	if code, _, errOut := run("config", "create", "--force"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got, want := readConfig(t, dir), "services:\n  redis:\n    ports:\n      redis: 6380\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateFailsNamingTheFileAndLeavesItUnchangedWhenItExists(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("redis"))
	writeConfig(t, dir, "services:\n  mailpit:\n")
	withRecorded(t, nil)
	code, _, errOut := run("config", "create")
	if code != 1 || !strings.HasPrefix(errOut, "devstack: ") || !strings.Contains(errOut, filepath.Join(dir, "devstack.yaml")) {
		t.Errorf("code=%d stderr=%q, want a devstack: error naming the file", code, errOut)
	}
	if got := readConfig(t, dir); got != "services:\n  mailpit:\n" {
		t.Errorf("file = %q, want it unchanged", got)
	}
}

func TestConfigCreateOverwritesAnExistingFileWithForce(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("redis"))
	writeConfig(t, dir, "services:\n  mailpit:\n")
	withRecorded(t, nil)
	if code, _, errOut := run("config", "create", "--force"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got, want := readConfig(t, dir), "services:\n  redis:\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateOverwritesAnInvalidFileWithForce(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("redis"))
	writeConfig(t, dir, "services: [oops\n")
	withRecorded(t, nil)
	if code, _, errOut := run("config", "create", "--force"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got, want := readConfig(t, dir), "services:\n  redis:\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateOverwritesAFileThatFailsValidationWithForce(t *testing.T) {
	for name, body := range map[string]string{
		"unknown service":   "services:\n  foo:\n",
		"host on postgres":  "services:\n  postgres:\n    host: true\n",
		"port out of range": "services:\n  redis:\n    ports:\n      redis: 99999\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := inProjectWithContainers(t, healthy("redis"))
			writeConfig(t, dir, body)
			withRecorded(t, nil)
			if code, _, errOut := run("config", "create", "--force"); code != 0 {
				t.Fatalf("code=%d stderr=%q", code, errOut)
			}
			if got, want := readConfig(t, dir), "services:\n  redis:\n"; got != want {
				t.Errorf("file = %q, want %q", got, want)
			}
		})
	}
}

func TestConfigCreateFailsAndWritesNoFileWhenNoServiceHasAContainer(t *testing.T) {
	for name, cs := range map[string][]stack.Container{
		"no containers":     nil,
		"only stopped ones": {{Service: "redis", State: "exited"}},
	} {
		t.Run(name, func(t *testing.T) {
			dir := inProjectWithContainers(t, cs...)
			withRecorded(t, nil)
			code, _, errOut := run("config", "create")
			if code != 1 || !strings.HasPrefix(errOut, "devstack: ") || !strings.Contains(errOut, "devstack up") {
				t.Errorf("code=%d stderr=%q, want a devstack: error suggesting devstack up", code, errOut)
			}
			if _, err := os.Stat(filepath.Join(dir, "devstack.yaml")); !os.IsNotExist(err) {
				t.Errorf("devstack.yaml exists (stat err = %v)", err)
			}
		})
	}
}

func TestConfigRejectsAnythingButCreate(t *testing.T) {
	inProjectWithContainers(t)
	for _, args := range [][]string{{"config"}, {"config", "make"}, {"config", "create", "extra"}} {
		if code, _, errOut := run(args...); code != 1 || !strings.Contains(errOut, "usage: devstack config create [--force]") {
			t.Errorf("%v: code=%d stderr=%q", args, code, errOut)
		}
	}
}

func TestConfigCreateRecordsSupersetOnPostgresAndNothingElseForDefaults(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("superset"))
	withRecorded(t, map[string]stack.Settings{"superset": {Version: "6.1.0", Database: "postgres"}})
	if code, _, errOut := run("config", "create"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got, want := readConfig(t, dir), "services:\n  superset:\n    database: postgres\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

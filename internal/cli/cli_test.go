package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/stack"
)

func run(args ...string) (code int, stdout, stderr string) {
	var out, errb bytes.Buffer
	code = Run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestListPrintsNameVersionPortsAndDescriptionForEachService(t *testing.T) {
	code, out, _ := run("list")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if want := len(catalog.All()) + 1; len(lines) != want { // header + one line per service
		t.Fatalf("got %d lines, want %d:\n%s", len(lines), want, out)
	}
	want := map[string][]string{
		"floci":    {"2.4.0", "floci.<project>.localhost", "AWS, GCP or Azure"},
		"postgres": {"18", "5432", "PostgreSQL"},
		"mysql":    {"8.4", "3306", "MySQL"},
		"mongodb":  {"8", "27017", "MongoDB"},
		"redis":    {"8", "6379", "Redis"},
		"rabbitmq": {"4", "5672", "rabbitmq.<project>.localhost", "RabbitMQ"},
		"mailpit":  {"v1", "1025", "mailpit.<project>.localhost", "SMTP catcher"},
		"elk":      {"8.19.23", "5044", "elasticsearch.<project>.localhost,kibana.<project>.localhost", "Elasticsearch, Logstash and Kibana"},
		"vault":    {"1.21", "vault.<project>.localhost", "Vault"},
		"kafka":    {"4.2.2", "9092", "Kafka"},
		"forgejo":  {"17", "2222", "forgejo.<project>.localhost", "git forge"},
		"ollama":   {"0.40.13", "11434 (11434 only on the host)", "ollama.<project>.localhost", "LLM"},
		"superset": {"6.1.0", "superset.<project>.localhost", "business intelligence"},
		"lgtm":     {"0.41.0", "4317", "4318", "grafana.<project>.localhost", "Grafana LGTM"},
		"litellm":  {"v1.113.4", "litellm.<project>.localhost", "AI gateway"},
	}
	for _, line := range lines[1:] {
		name := strings.Fields(line)[0]
		for _, frag := range want[name] {
			if !strings.Contains(line, frag) {
				t.Errorf("line for %s = %q, missing %q", name, line, frag)
			}
		}
		delete(want, name)
	}
	if len(want) != 0 {
		t.Errorf("services missing from list output: %v", want)
	}
}

func TestNoArgumentsPrintsUsageAndExitsZero(t *testing.T) {
	code, out, _ := run()
	if code != 0 || !strings.Contains(out, "Usage: devstack <command>") || !strings.Contains(out, "list") {
		t.Errorf("code=%d out=%q", code, out)
	}
}

func TestListNotesThatTheReaderPortIsUsedOnlyWithReplication(t *testing.T) {
	_, out, _ := run("list")
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "postgres") && !strings.Contains(line, "5432,5433 (5433 only with replica)") {
			t.Errorf("postgres line = %q, want ports 5432,5433 (5433 only with replica)", line)
		}
	}
}

func TestListNotesThatTheMySQLReaderPortIsUsedOnlyWithReplication(t *testing.T) {
	_, out, _ := run("list")
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "mysql") && !strings.Contains(line, "3306,3307 (3307 only with replica)") {
			t.Errorf("mysql line = %q, want ports 3306,3307 (3307 only with replica)", line)
		}
	}
}

func TestUnknownCommandFailsNamingItAndShowingUsage(t *testing.T) {
	code, _, errOut := run("bogus")
	if code == 0 || !strings.Contains(errOut, `unknown command "bogus"`) || !strings.Contains(errOut, "Usage: devstack <command>") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestHelpFlagsPrintUsageToStdoutAndExitZero(t *testing.T) {
	for _, arg := range []string{"help", "-h", "--help"} {
		code, out, errOut := run(arg)
		if code != 0 || !strings.Contains(out, "Usage: devstack <command>") || errOut != "" {
			t.Errorf("%s: code=%d stdout=%q stderr=%q", arg, code, out, errOut)
		}
	}
}

func withFakeCommand(t *testing.T, dockerErr error) *bool {
	t.Helper()
	ran := false
	commands["fake"] = func([]string, io.Writer) error { ran = true; return nil }
	checkDocker = func(context.Context) error { return dockerErr }
	t.Cleanup(func() { delete(commands, "fake"); checkDocker = stack.CheckDocker })
	return &ran
}

func TestCommandFailsBeforeRunningWhenDockerIsUnavailable(t *testing.T) {
	ran := withFakeCommand(t, errors.New("docker is not running: start Docker Desktop, OrbStack or Colima"))
	code, _, errOut := run("fake")
	if code == 0 || *ran || !strings.Contains(errOut, "docker is not running") {
		t.Errorf("code=%d ran=%v stderr=%q", code, *ran, errOut)
	}
}

func TestCommandRunsWhenDockerIsAvailable(t *testing.T) {
	ran := withFakeCommand(t, nil)
	if code, _, errOut := run("fake"); code != 0 || !*ran {
		t.Errorf("code=%d ran=%v stderr=%q", code, *ran, errOut)
	}
}

func TestListWorksWithoutDocker(t *testing.T) {
	withFakeCommand(t, errors.New("docker is not installed"))
	if code, _, errOut := run("list"); code != 0 {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestListShowsSupersetWithNoHostPorts(t *testing.T) {
	_, out, _ := run("list")
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "superset") && !strings.Contains(line, "superset.<project>.localhost") {
			t.Errorf("superset line = %q, want the proxy hostname", line)
		}
		if strings.HasPrefix(line, "superset") && strings.Contains(line, "8088") {
			t.Errorf("superset line = %q, must not list a host port", line)
		}
	}
}

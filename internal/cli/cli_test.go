package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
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

func TestShortcutsRunTheSameCommandAsTheFullNameWithArgsUnchanged(t *testing.T) {
	shortcuts := map[string]string{
		"s": "status", "ls": "list", "l": "logs", "c": "config", "d": "down", "u": "up",
		"e": "env", "ol": "ollama", "pr": "project", "sw": "swarm",
	}
	for short, full := range shortcuts {
		old := commands[full]
		var got []string
		commands[full] = func(args []string, w io.Writer) error {
			got = args
			fmt.Fprintf(w, "ran %s\n", full)
			return errors.New("usage: devstack " + full)
		}
		checkDocker = func(context.Context) error { return nil }
		code, out, errOut := run(short, "--timeout", "5m", "postgres", "-h")
		wantCode, wantOut, wantErr := run(full, "--timeout", "5m", "postgres", "-h")
		commands[full] = old
		checkDocker = stack.CheckDocker
		if code != 1 || code != wantCode || out != wantOut || errOut != wantErr {
			t.Errorf("%s vs %s: (%d,%q,%q) != (%d,%q,%q)", short, full, code, out, errOut, wantCode, wantOut, wantErr)
		}
		if strings.Join(got, " ") != "--timeout 5m postgres -h" {
			t.Errorf("%s: args = %v", short, got)
		}
		if !strings.Contains(errOut, "usage: devstack "+full) {
			t.Errorf("%s: error %q lost the full command name", short, errOut)
		}
	}
}

func TestListAndSwarmShortcutsSkipTheDockerCheckOthersDoNot(t *testing.T) {
	checkDocker = func(context.Context) error { return errors.New("docker is not running") }
	t.Cleanup(func() { checkDocker = stack.CheckDocker })
	if code, out, errOut := run("ls"); code != 0 || strings.Contains(errOut, "docker") || !strings.Contains(out, "NAME") {
		t.Errorf("ls: code=%d stderr=%q", code, errOut)
	}
	if _, _, errOut := run("sw"); strings.Contains(errOut, "docker is not running") {
		t.Errorf("sw hit the Docker check: %q", errOut)
	}
	for _, short := range []string{"s", "l", "c", "d", "u", "e", "ol", "pr"} {
		code, _, errOut := run(short)
		if code != 1 || errOut != "devstack: docker is not running\n" {
			t.Errorf("%s: code=%d stderr=%q", short, code, errOut)
		}
	}
}

func TestOllamaLsSubcommandIsNotAffectedByShortcuts(t *testing.T) {
	if _, ok := shortcuts["ls"]; !ok || shortcuts["ls"] != "list" {
		t.Fatalf("top-level ls must resolve to list")
	}
}

func TestHelpScreenListsEveryCommandInOrderWithShortcutNameAndUsage(t *testing.T) {
	for _, args := range [][]string{{}, {"help"}, {"-h"}, {"--help"}} {
		code, out, errOut := run(args...)
		if code != 0 || errOut != "" || !strings.HasPrefix(out, "Usage: devstack <command> [args]\n") {
			t.Fatalf("%v: code=%d stderr=%q stdout=%q", args, code, errOut, out)
		}
		last := -1
		for _, h := range []string{
			"u, up [--timeout 120s] [service...]", "d, down [--volumes]", "s, status", "l, logs [service...]",
			"e, env", "ls, list", "c, config create [--force]", "ol, ollama ls | pull <model>...",
			"pr, project compose", "sw, swarm create|start|stop|status|delete",
		} {
			i := strings.Index(out, "\n"+h+"\n")
			if i <= last {
				t.Errorf("%v: heading %q missing or out of order:\n%s", args, h, out)
			}
			last = i
		}
	}
}

func TestHelpScreenListsSubcommandsAndStatesDockerAndFolderScope(t *testing.T) {
	_, out, _ := run("help")
	for _, want := range []string{
		"create [--force]", "ls ", "pull <model>...", "compose", "create ", "start ", "stop ", "status ", "delete ",
		"Doesn't need Docker", "current folder's stack", "devstack <command> -h",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("help screen is missing %q:\n%s", want, out)
		}
	}
	if strings.Count(out, "Doesn't need Docker") != 2 {
		t.Errorf("only list and swarm should say they don't need Docker:\n%s", out)
	}
}

func TestUnknownCommandPrintsTheHelpScreenToStderrOnly(t *testing.T) {
	code, out, errOut := run("x")
	_, help, _ := run("help")
	if code != 1 || out != "" || errOut != "devstack: unknown command \"x\"\n"+help {
		t.Errorf("code=%d stdout=%q stderr=%q", code, out, errOut)
	}
}

func TestCommandHelpPrintsOnlyThatSectionWithoutCheckingDocker(t *testing.T) {
	checkDocker = func(context.Context) error { return errors.New("docker is not running") }
	t.Cleanup(func() { checkDocker = stack.CheckDocker })
	_, screen, _ := run("help")
	for _, sec := range helpSections {
		var want strings.Builder
		sec.print(&want)
		if !strings.Contains(screen, want.String()) {
			t.Fatalf("section for %s is not part of the help screen", sec.name)
		}
		for _, cmd := range []string{sec.name, sec.short} {
			for _, flag := range []string{"-h", "--help"} {
				code, out, errOut := run(cmd, flag)
				if code != 0 || out != want.String() || errOut != "" {
					t.Errorf("%s %s: code=%d stdout=%q stderr=%q, want section %q", cmd, flag, code, out, errOut, want.String())
				}
			}
		}
	}
}

func TestHelpFlagOnlyCountsAsTheFirstArgumentAfterTheCommand(t *testing.T) {
	ran := withFakeCommand(t, nil)
	realUp, realSwarm := commands["up"], commands["swarm"]
	commands["up"], commands["swarm"] = commands["fake"], commands["fake"]
	t.Cleanup(func() { commands["up"], commands["swarm"] = realUp, realSwarm })
	for _, args := range [][]string{{"up", "postgres", "-h"}, {"swarm", "create", "-h"}} {
		*ran = false
		if code, out, _ := run(args...); code != 0 || !*ran || out != "" {
			t.Errorf("%v: code=%d ran=%v stdout=%q", args, code, *ran, out)
		}
	}
}

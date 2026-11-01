package cli

import (
	"bytes"
	"strings"
	"testing"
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
	if len(lines) != 10 { // header + 9 services
		t.Fatalf("got %d lines, want 10:\n%s", len(lines), out)
	}
	want := map[string][]string{
		"floci-aws": {"2.4.0", "4566", "Local AWS API emulator"},
		"postgres":  {"18", "5432", "PostgreSQL"},
		"redis":     {"8", "6379", "Redis"},
		"rabbitmq":  {"4", "5672,15672", "RabbitMQ"},
		"mailpit":   {"v1", "1025,8025", "SMTP catcher"},
		"elk":       {"8.19.23", "9200,5044,5601", "Elasticsearch, Logstash and Kibana"},
		"vault":     {"1.21", "8200", "Vault"},
		"kafka":     {"4.2.2", "9092", "Kafka"},
		"forgejo":   {"17", "3000,2222", "git forge"},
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

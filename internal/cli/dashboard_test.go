package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/linkrjr/devstack/internal/config"
)

// withProxyPort points the global config at a proxy on port for the test.
func withProxyPort(t *testing.T, port string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("proxy:\n  port: "+port+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := config.GlobalPath
	config.GlobalPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { config.GlobalPath = old })
}

func lastLine(out string) string {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	return lines[len(lines)-1]
}

func TestUpPrintsTheDashboardURLAfterTheConnectionDetails(t *testing.T) {
	inProject(t, "")
	code, out, errOut := run("up", "postgres", "mailpit")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got := lastLine(out); got != "Dashboard: http://home.localhost" {
		t.Errorf("last line = %q, want the dashboard URL\n%s", got, out)
	}
	if strings.Index(out, "Dashboard:") < strings.Index(out, "postgres://") {
		t.Errorf("dashboard URL printed before the connection details:\n%s", out)
	}
}

func TestUpAddsTheProxyPortToTheDashboardURLWhenItIsNot80(t *testing.T) {
	withProxyPort(t, "8088")
	inProject(t, "")
	_, out, _ := run("up", "redis")
	if got := lastLine(out); got != "Dashboard: http://home.localhost:8088" {
		t.Errorf("last line = %q", got)
	}
}

func TestUpPrintsNoDashboardURLForAStackOnTheHostOnly(t *testing.T) {
	call := inProject(t, "services:\n  ollama:\n    host: true\n")
	_, out, _ := run("up")
	if !call.specs[0].Host || strings.Contains(out, "Dashboard:") {
		t.Errorf("output names a dashboard although nothing runs in Docker:\n%s", out)
	}
}

func TestStatusPrintsTheDashboardURLAfterTheServices(t *testing.T) {
	inProjectWithContainers(t, healthy("postgres"), healthy("redis"))
	code, out, errOut := run("status")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got := lastLine(out); got != "Dashboard: http://home.localhost" {
		t.Errorf("last line = %q\n%s", got, out)
	}
}

func TestStatusAddsTheProxyPortToTheDashboardURLWhenItIsNot80(t *testing.T) {
	withProxyPort(t, "8088")
	inProjectWithContainers(t, healthy("redis"))
	_, out, _ := run("status")
	if got := lastLine(out); got != "Dashboard: http://home.localhost:8088" {
		t.Errorf("last line = %q", got)
	}
}

func TestStatusPrintsNoDashboardURLWhenNothingRuns(t *testing.T) {
	inProjectWithContainers(t)
	_, out, _ := run("status")
	if strings.Contains(out, "Dashboard:") {
		t.Errorf("output = %q", out)
	}
}

func TestListDoesNotMentionTheDashboard(t *testing.T) {
	_, out, _ := run("list")
	if strings.Contains(out, "Dashboard") || strings.Contains(out, "home.localhost") {
		t.Errorf("list output changed:\n%s", out)
	}
}

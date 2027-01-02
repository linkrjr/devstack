//go:build integration

package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/devstack/internal/config"
)

// Run with: go test -tags integration -run 'Shared|OldDevstackProxy' ./internal/stack
// Needs a running Docker. The shared project is one per machine: these tests
// take it over on a free port and remove it (and the test projects) at the end.

// freePort is a TCP port nothing listens on.
func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// withProxyPort makes the global config put the proxy on port for the test.
func withProxyPort(t *testing.T, port int) {
	t.Helper()
	path, err := config.GlobalPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(fmt.Sprintf("proxy:\n  port: %d\n", port)), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })
}

func dockerOut(t *testing.T, args ...string) string {
	t.Helper()
	var out, errb bytes.Buffer
	if err := execDocker(context.Background(), "", nil, &out, &errb, args...); err != nil {
		t.Fatalf("docker %s: %v: %s", strings.Join(args, " "), err, errb.String())
	}
	return strings.TrimSpace(out.String())
}

// composeProjects are the names of every Compose project, running or not.
func composeProjects(t *testing.T) []string {
	t.Helper()
	var listed []struct{ Name string }
	if err := json.Unmarshal([]byte(dockerOut(t, "compose", "ls", "--all", "--format", "json")), &listed); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, p := range listed {
		names = append(names, p.Name)
	}
	return names
}

// devstackProjectsOtherThan are the Compose projects with devstack containers
// whose names are not in own, that would keep the shared project alive.
func devstackProjectsOtherThan(t *testing.T, own ...string) []string {
	t.Helper()
	var others []string
	for _, p := range strings.Fields(dockerOut(t, "ps", "-a", "--filter", "label=devstack.service", "--format", `{{.Label "com.docker.compose.project"}}`)) {
		if p != sharedProject && p != oldProxyProject && !slices.Contains(own, p) && !slices.Contains(others, p) {
			others = append(others, p)
		}
	}
	return others
}

// waitFor retries check for up to timeout and fails with its last error.
func waitFor(t *testing.T, timeout time.Duration, check func() error) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		err := check()
		if err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
	}
}

// dashboardGet GETs path of the dashboard through the proxy on port.
func dashboardGet(port int, path string) (int, string, error) {
	req, _ := http.NewRequest(http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d%s", port, path), nil)
	req.Host = fmt.Sprintf("home.localhost:%d", port)
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(body), nil
}

// dashboardEntry is a service Homepage lists: its group, name and link.
type dashboardEntry struct{ group, name, href string }

// dashboardEntries are the services the dashboard on port lists now.
func dashboardEntries(port int) ([]dashboardEntry, error) {
	code, body, err := dashboardGet(port, "/api/services")
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, fmt.Errorf("GET /api/services = %d: %s", code, body)
	}
	var groups []struct {
		Name     string
		Services []struct{ Name, Href string }
	}
	if err := json.Unmarshal([]byte(body), &groups); err != nil {
		return nil, fmt.Errorf("/api/services is not JSON: %w: %s", err, body)
	}
	var out []dashboardEntry
	for _, g := range groups {
		for _, s := range g.Services {
			out = append(out, dashboardEntry{g.Name, s.Name, s.Href})
		}
	}
	return out, nil
}

// hasEntry checks that the dashboard lists name in group, and returns its link.
func hasEntry(port int, group, name string) (string, error) {
	entries, err := dashboardEntries(port)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.group == group && e.name == name {
			return e.href, nil
		}
	}
	return "", fmt.Errorf("the dashboard does not list %s in group %s yet: %v", name, group, entries)
}

// cleanShared removes the test projects and the shared project, or the old
// proxy project, whatever state a failed test left them in.
func cleanShared(t *testing.T, stacks ...Stack) {
	t.Helper()
	t.Cleanup(func() {
		ctx := context.Background()
		for _, s := range stacks {
			_ = s.Down(ctx, true, io.Discard, io.Discard)
		}
		for _, p := range []string{sharedProject, oldProxyProject} {
			_ = Stack{Name: p, run: execDocker}.Compose(ctx, nil, io.Discard, io.Discard, "down")
		}
	})
}

func itestStack(name, label string) Stack {
	return Stack{Name: "devstack-itest-" + name, Host: label, run: execDocker}
}

// itestSpec is the catalog service name for label, its host ports moved clear
// of the services already running, and exposed through the proxy on port.
func itestSpec(t *testing.T, name, label string, port int) config.Resolved {
	t.Helper()
	sp := spec(t, name)
	for n, p := range sp.Values.Port {
		sp.Values.Port[n] = p + 20000
	}
	sp.Expose(label, port)
	return sp
}

func TestSharedProjectServesTheDashboardOfEveryProjectAndFollowsUpAndDown(t *testing.T) { // AC1, AC2, AC3, AC8, AC9, AC14
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	port := freePort(t)
	withProxyPort(t, port)
	one, two := itestStack("dash-one", "itestdashone"), itestStack("dash-two", "itestdashtwo")
	cleanShared(t, one, two)
	foreign := devstackProjectsOtherThan(t, one.Name, two.Name)

	// AC2: redis has no hostname, and `up` still starts the shared project.
	if err := one.Up(ctx, []config.Resolved{itestSpec(t, "redis", "itestdashone", port)}, 5*time.Minute, io.Discard); err != nil {
		t.Fatal(err)
	}
	// AC1: one shared project with the proxy and the dashboard, and no old proxy project.
	projects := composeProjects(t)
	if !slices.Contains(projects, "devstack-shared") || slices.Contains(projects, "devstack-proxy") {
		t.Errorf("compose projects = %v, want devstack-shared and no devstack-proxy", projects)
	}
	services := strings.Fields(dockerOut(t, "ps", "--filter", "label=com.docker.compose.project=devstack-shared", "--format", `{{.Label "com.docker.compose.service"}}`))
	for _, want := range []string{"traefik", "homepage"} {
		if !slices.Contains(services, want) {
			t.Errorf("shared project services = %v, want %s", services, want)
		}
	}
	for container, service := range map[string]string{"devstack-proxy": "traefik", "devstack-home": "homepage"} {
		if got := dockerOut(t, "inspect", "--format", `{{index .Config.Labels "com.docker.compose.service"}} {{.State.Running}}`, container); got != service+" true" {
			t.Errorf("container %s = %q, want the %s service running", container, got, service)
		}
	}

	// AC8: the dashboard answers for home.localhost on the proxy port.
	waitFor(t, 90*time.Second, func() error {
		code, body, err := dashboardGet(port, "/")
		switch {
		case err != nil:
			return err
		case code != http.StatusOK || !strings.Contains(body, "devstack"):
			return fmt.Errorf("GET / = %d, want the devstack dashboard: %.200s", code, body)
		}
		return nil
	})

	// AC9 and AC14: the service shows in its project's group without anything restarted.
	waitFor(t, 60*time.Second, func() error { _, err := hasEntry(port, "itestdashone", "redis"); return err })

	// A second project, with a hostname: its entry links to it.
	if err := two.Up(ctx, []config.Resolved{itestSpec(t, "mailpit", "itestdashtwo", port)}, 5*time.Minute, io.Discard); err != nil {
		t.Fatal(err)
	}
	var href string
	waitFor(t, 60*time.Second, func() (err error) { href, err = hasEntry(port, "itestdashtwo", "mailpit"); return })
	if want := fmt.Sprintf("http://mailpit.itestdashtwo.localhost:%d", port); href != want {
		t.Errorf("mailpit link = %q, want %q", href, want)
	}
	if _, err := hasEntry(port, "itestdashone", "redis"); err != nil {
		t.Errorf("the first project left the dashboard when the second came: %v", err)
	}

	// AC3 and AC14: down in one project leaves the shared project, and its entries go.
	if err := one.Down(ctx, true, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 60*time.Second, func() error {
		if _, err := hasEntry(port, "itestdashone", "redis"); err == nil {
			return fmt.Errorf("redis is still on the dashboard after down")
		}
		return nil
	})
	if got := dockerOut(t, "inspect", "--format", "{{.State.Running}}", "devstack-home"); got != "true" {
		t.Errorf("down in one project stopped the dashboard while another has containers")
	}
	if _, err := hasEntry(port, "itestdashtwo", "mailpit"); err != nil {
		t.Errorf("the second project left the dashboard: %v", err)
	}

	// AC3: down in the last project removes the shared project. A machine with
	// other devstack projects keeps it, rightly, so that part only runs on a clean one.
	if err := two.Down(ctx, true, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if len(foreign) > 0 {
		t.Logf("not checking removal of the shared project: other devstack projects have containers: %v", foreign)
		return
	}
	if projects := composeProjects(t); slices.Contains(projects, "devstack-shared") {
		t.Errorf("compose projects = %v, want devstack-shared removed by the last down", projects)
	}
}

func TestUpReplacesAnOldDevstackProxyProject(t *testing.T) { // AC6
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	port := freePort(t)
	withProxyPort(t, port)
	s := itestStack("migrate", "itestmigrate")
	cleanShared(t, s)

	// What an older devstack ran: a project devstack-proxy with a container devstack-proxy.
	old, err := json.Marshal(map[string]any{
		"name": "devstack-proxy",
		"services": map[string]any{"traefik": map[string]any{
			"image": "busybox:1.37", "container_name": "devstack-proxy",
			"command": []string{"sleep", "600"},
			"labels":  map[string]string{"devstack.service": "proxy"},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := (Stack{Name: "devstack-proxy", run: execDocker}).Compose(ctx, old, &out, &out, "up", "--detach", "--quiet-pull"); err != nil {
		t.Fatalf("%v: %s", err, out.String())
	}
	if !slices.Contains(composeProjects(t), "devstack-proxy") {
		t.Fatal("the old devstack-proxy project did not start")
	}

	if err := s.Up(ctx, []config.Resolved{itestSpec(t, "redis", "itestmigrate", port)}, 5*time.Minute, io.Discard); err != nil {
		t.Fatal(err)
	}
	projects := composeProjects(t)
	if slices.Contains(projects, "devstack-proxy") || !slices.Contains(projects, "devstack-shared") {
		t.Errorf("compose projects = %v, want devstack-shared and no devstack-proxy", projects)
	}
	if got := dockerOut(t, "inspect", "--format", `{{.Config.Image}}`, "devstack-proxy"); !strings.HasPrefix(got, "traefik:") {
		t.Errorf("container devstack-proxy runs %q, want traefik", got)
	}
}

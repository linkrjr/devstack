//go:build swarm

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// Run with: go test -tags swarm -timeout 40m ./internal/cli
// Boots real Lima VMs (slow) and needs limactl and docker on the PATH. Only one
// swarm cluster can exist per machine, so it fails if a devstack-swarm VM is
// already there. It deletes every VM, the devstack-swarm context and the
// recorded node counts when it ends.

func sh(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func swarmVMs(t *testing.T) []string {
	t.Helper()
	return strings.Fields(sh(t, "limactl", "list", "--format", "{{.Name}}"))
}

// freshSwarm fails when swarm VMs exist, and schedules the full cleanup, which
// also makes the user's current docker context current again. It returns that
// context: the Mac's own Docker, which tests that switch contexts run on.
func freshSwarm(t *testing.T) string {
	t.Helper()
	original := sh(t, "docker", "context", "show")
	for _, n := range swarmVMs(t) {
		if strings.HasPrefix(n, "devstack-swarm-") {
			t.Fatalf("%s already exists: delete it before running this test", n)
		}
	}
	t.Cleanup(func() {
		for _, n := range swarmVMs(t) {
			if strings.HasPrefix(n, "devstack-swarm-") {
				exec.Command("limactl", "delete", "--force", n).Run()
			}
		}
		// Back to the user's context before the swarm one is removed.
		exec.Command("docker", "context", "use", original).Run()
		exec.Command("docker", "context", "rm", "--force", "devstack-swarm").Run()
		// The route and, when no project needs it, the proxy; fails harmlessly without local Docker.
		stack.RemoveArcaneRoute(context.Background(), original)
		if home, err := os.UserHomeDir(); err == nil {
			os.Remove(filepath.Join(home, ".config", "devstack", "swarm.json"))
			os.Remove(filepath.Join(home, ".config", "devstack", "arcane.json"))
		}
	})
	return original
}

func nodeLs(t *testing.T) []string {
	t.Helper()
	out := sh(t, "docker", "--context", "devstack-swarm", "node", "ls", "--format", "{{.Hostname}} {{.Status}} {{.ManagerStatus}}")
	return strings.Split(out, "\n")
}

func countRole(rows []string, role string) int {
	n := 0
	for _, r := range rows {
		if strings.HasSuffix(r, " "+role) {
			n++
		}
	}
	return n
}

func TestSwarmCreateDefaultBuildsAWorkingThreeNodeCluster(t *testing.T) {
	freshSwarm(t)
	before := sh(t, "docker", "context", "show")

	code, out, errOut := run("swarm", "create")
	t.Log(out)
	if code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}

	// AC1: three Ready nodes, one Leader.
	rows := nodeLs(t)
	if len(rows) != 3 || countRole(rows, "Leader") != 1 {
		t.Fatalf("nodes = %v", rows)
	}
	for _, r := range rows {
		if !strings.Contains(r, " Ready") {
			t.Errorf("not ready: %s", r)
		}
	}
	for _, n := range []string{"devstack-swarm-manager-1", "devstack-swarm-worker-1", "devstack-swarm-worker-2"} {
		if !strings.Contains(strings.Join(rows, "\n"), n+" ") {
			t.Errorf("node %s missing from %v", n, rows)
		}
	}

	// AC4: the context exists and the current one is unchanged.
	if after := sh(t, "docker", "context", "show"); after != before {
		t.Errorf("current context %q -> %q", before, after)
	}

	// AC5: a published service answers on 127.0.0.1 and spreads over nodes.
	d := func(args ...string) string {
		return sh(t, "docker", append([]string{"--context", "devstack-swarm"}, args...)...)
	}
	d("service", "create", "--name", "web", "--publish", "8080:80", "--replicas", "3", "nginx")
	deadline := time.Now().Add(5 * time.Minute)
	client := &http.Client{Timeout: 5 * time.Second} // a stuck request must not hang the poll
	for {
		resp, err := client.Get("http://127.0.0.1:8080")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == 200 {
				break
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("no answer on 127.0.0.1:8080: %v", err)
		}
		time.Sleep(3 * time.Second)
	}
	nodes := map[string]bool{}
	for time.Now().Before(deadline) && len(nodes) < 2 {
		for _, n := range strings.Fields(d("service", "ps", "web", "--filter", "desired-state=running", "--format", "{{.Node}}")) {
			nodes[n] = true
		}
		time.Sleep(2 * time.Second)
	}
	if len(nodes) < 2 {
		t.Errorf("tasks run on %v", nodes)
	}
	fmt.Println("service nodes:", nodes)
}

// arcaneLogin reads the password swarm create saved, and checks the file is owner-only.
func arcaneLogin(t *testing.T) (user, password string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".config", "devstack", "arcane.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("%s mode = %v", path, info.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var l struct{ Username, Password string }
	if err := json.Unmarshal(data, &l); err != nil {
		t.Fatal(err)
	}
	return l.Username, l.Password
}

// arcaneCall calls Arcane's API on the direct URL with the saved static API
// key, sending body as JSON when it isn't nil, and decodes the reply into into.
func arcaneCall(t *testing.T, method, path string, body, into any) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(home, ".config", "devstack", "arcane.json"))
	if err != nil {
		t.Fatal(err)
	}
	var l struct {
		APIKey string `json:"apiKey"`
	}
	if err := json.Unmarshal(data, &l); err != nil {
		t.Fatal(err)
	}
	var in io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		in = bytes.NewReader(payload)
	}
	req, _ := http.NewRequest(method, "http://127.0.0.1:3552/api"+path, in)
	req.Header.Set("X-Api-Key", l.APIKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	reply, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 400 {
		t.Fatalf("%s %s: %d %s", method, path, resp.StatusCode, reply)
	}
	if err := json.Unmarshal(reply, into); err != nil {
		t.Fatalf("%s %s: %v\n%s", method, path, err, reply)
	}
}

func arcaneGet(t *testing.T, path string, into any) {
	t.Helper()
	arcaneCall(t, http.MethodGet, path, nil, into)
}

// assertArcaneSeesEveryNode checks that every worker's agent shows connected
// and that Arcane's Swarm view lists the three nodes of the default cluster,
// each bound to a connected agent whose containers can be listed.
func assertArcaneSeesEveryNode(t *testing.T) {
	t.Helper()
	var agents struct {
		Data []struct {
			Name      string
			Connected *bool
		}
	}
	arcaneGet(t, "/agents?limit=100", &agents)
	connected := map[string]bool{}
	for _, a := range agents.Data {
		connected[a.Name] = connected[a.Name] || a.Connected != nil && *a.Connected
	}
	for _, n := range []string{"devstack-swarm-worker-1", "devstack-swarm-worker-2"} {
		if !connected[n] {
			t.Errorf("agent %s not connected: %v", n, connected)
		}
	}
	var nodes struct {
		Data []struct {
			Hostname string
			Agent    struct {
				State         string
				EnvironmentID string `json:"environmentId"`
			}
		}
	}
	arcaneGet(t, "/agents/0/swarm/nodes", &nodes)
	if len(nodes.Data) != 3 {
		t.Fatalf("swarm nodes = %+v", nodes.Data)
	}
	for _, n := range nodes.Data {
		if n.Agent.State != "connected" || n.Agent.EnvironmentID == "" {
			t.Errorf("node %s: agent %+v", n.Hostname, n.Agent)
			continue
		}
		var containers struct{ Data []struct{ Names []string } }
		arcaneGet(t, "/agents/"+n.Agent.EnvironmentID+"/containers", &containers)
		if len(containers.Data) == 0 {
			t.Errorf("node %s lists no containers", n.Hostname)
		}
	}
}

// assertOneArcaneEntryPerWorker checks that Arcane lists exactly one agent
// entry under each worker's name of the default cluster, none left behind by an
// agent that was enrolled again.
func assertOneArcaneEntryPerWorker(t *testing.T) {
	t.Helper()
	var agents struct{ Data []struct{ Name string } }
	arcaneGet(t, "/agents?limit=100", &agents)
	entries := map[string]int{}
	for _, a := range agents.Data {
		entries[a.Name]++
	}
	for _, n := range []string{"devstack-swarm-worker-1", "devstack-swarm-worker-2"} {
		if entries[n] != 1 {
			t.Errorf("Arcane lists %d agents named %s, want 1: %+v", entries[n], n, agents.Data)
		}
	}
}

func TestSwarmCreateEnrollsAnAgentOnEveryOtherNodeAndArcaneListsEveryNodeAndItsContainers(t *testing.T) {
	freshSwarm(t)
	code, out, errOut := run("swarm", "create")
	t.Log(out)
	if code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}

	// AC2: an agent container on the workers and none on the manager.
	for _, n := range []string{"devstack-swarm-worker-1", "devstack-swarm-worker-2"} {
		if name := sh(t, "limactl", "shell", n, "sudo", "docker", "ps", "--filter", "name=arcane-agent", "--format", "{{.Names}}"); name != "arcane-agent" {
			t.Errorf("%s container = %q", n, name)
		}
	}
	if name := sh(t, "limactl", "shell", "devstack-swarm-manager-1", "sudo", "docker", "ps", "--filter", "name=arcane-agent", "--format", "{{.Names}}"); name != "" {
		t.Errorf("agent on the manager: %q", name)
	}

	// AC2, AC3: every agent shows connected, and the Swarm view lists every node and its containers.
	assertArcaneSeesEveryNode(t)
}

func TestSwarmCreateStartsArcaneOnTheFirstManagerAndTheSavedLoginSignsIn(t *testing.T) {
	freshSwarm(t)
	code, out, errOut := run("swarm", "create", "--managers", "1", "--workers", "0")
	if code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}
	user, password := arcaneLogin(t)
	if user != "arcane" || !strings.Contains(out, password) || !strings.Contains(out, "http://127.0.0.1:3552") {
		t.Errorf("user=%q, output lacks the URL or password:\n%s", user, out)
	}

	// AC1: the sign-in page is served and the saved login signs in without a password change.
	resp, err := http.Get("http://127.0.0.1:3552/")
	if err != nil || resp.StatusCode != 200 {
		t.Fatalf("sign-in page: %v %v", resp, err)
	}
	resp.Body.Close()
	body, _ := json.Marshal(map[string]string{"username": user, "password": password})
	resp, err = http.Post("http://127.0.0.1:3552/api/auth/login", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	reply, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(reply), `"requiresPasswordChange":false`) {
		t.Errorf("login %d: %s", resp.StatusCode, reply)
	}

	// AC2: a plain container, not a Swarm service.
	if svc := sh(t, "docker", "--context", "devstack-swarm", "service", "ls", "--quiet"); svc != "" {
		t.Errorf("services: %s", svc)
	}
	if name := sh(t, "limactl", "shell", "devstack-swarm-manager-1", "sudo", "docker", "ps", "--filter", "name=arcane", "--format", "{{.Names}}"); name != "arcane" {
		t.Errorf("container = %q", name)
	}
}

func TestSwarmCreateWithNoArcaneLeavesNoArcaneBehind(t *testing.T) {
	freshSwarm(t)
	if code, _, errOut := run("swarm", "create", "--managers", "1", "--workers", "0", "--no-arcane"); code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}
	if ps := sh(t, "limactl", "shell", "devstack-swarm-manager-1", "sudo", "docker", "ps", "--format", "{{.Names}}"); ps != "" {
		t.Errorf("containers: %s", ps)
	}
	if resp, err := http.Get("http://127.0.0.1:3552/"); err == nil {
		resp.Body.Close()
		t.Error("something answers on 127.0.0.1:3552")
	}
	if home, err := os.UserHomeDir(); err == nil {
		if _, err := os.Stat(filepath.Join(home, ".config", "devstack", "arcane.json")); !os.IsNotExist(err) {
			t.Errorf("saved login: %v", err)
		}
	}
}

func TestSwarmDeleteRemovesTheSavedArcaneLogin(t *testing.T) {
	freshSwarm(t)
	if code, _, errOut := run("swarm", "create", "--managers", "1", "--workers", "0"); code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}
	if code, _, errOut := run("swarm", "delete"); code != 0 {
		t.Fatalf("delete exited %d: %s", code, errOut)
	}
	home, _ := os.UserHomeDir()
	if _, err := os.Stat(filepath.Join(home, ".config", "devstack", "arcane.json")); !os.IsNotExist(err) {
		t.Errorf("saved login: %v", err)
	}
}

func TestSwarmCreateWithThreeManagersMakesAllNodesManagers(t *testing.T) {
	freshSwarm(t)
	if code, _, errOut := run("swarm", "create", "--managers", "3", "--workers", "0"); code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}
	rows := nodeLs(t)
	if len(rows) != 3 || countRole(rows, "Leader") != 1 || countRole(rows, "Reachable") != 2 {
		t.Errorf("nodes = %v", rows)
	}
	for _, r := range rows {
		if !strings.Contains(r, " Ready") {
			t.Errorf("not ready: %s", r)
		}
	}
}

func TestSwarmCreateRerunIsANoOpThenRestoresADeletedWorker(t *testing.T) {
	freshSwarm(t)
	if code, _, errOut := run("swarm", "create"); code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}

	// AC6: a second create on a healthy cluster changes nothing.
	before := sh(t, "limactl", "list", "--format", "{{.Name}} {{.Status}}")
	code, out, errOut := run("swarm", "create")
	if code != 0 || !strings.Contains(out, "devstack-swarm-worker-2") {
		t.Fatalf("re-run exited %d: %s\n%s", code, errOut, out)
	}
	if after := sh(t, "limactl", "list", "--format", "{{.Name}} {{.Status}}"); after != before {
		t.Errorf("VMs changed:\n%s\n->\n%s", before, after)
	}

	// AC7: a worker deleted by hand is recreated and rejoined as a worker.
	sh(t, "limactl", "delete", "--force", "devstack-swarm-worker-2")
	if code, _, errOut := run("swarm", "create"); code != 0 {
		t.Fatalf("repair exited %d: %s", code, errOut)
	}
	rows := nodeLs(t)
	if len(rows) != 3 {
		t.Fatalf("nodes = %v", rows)
	}
	for _, r := range rows {
		if !strings.Contains(r, " Ready") {
			t.Errorf("not ready: %s", r)
		}
	}
}

func TestSwarmCreateRerunWithOtherCountsFailsAndChangesNothing(t *testing.T) {
	freshSwarm(t)
	if code, _, errOut := run("swarm", "create", "--managers", "1", "--workers", "0"); code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}
	before := sh(t, "limactl", "list", "--format", "{{.Name}} {{.Status}}")
	code, _, errOut := run("swarm", "create")
	if code != 1 || !strings.Contains(errOut, "devstack swarm delete") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	if after := sh(t, "limactl", "list", "--format", "{{.Name}} {{.Status}}"); after != before {
		t.Errorf("VMs changed:\n%s\n->\n%s", before, after)
	}
}

// localContainers lists the names of the containers (running or not) on the
// Mac's docker context local that match the docker ps filter.
func localContainers(t *testing.T, local, filter string) []string {
	t.Helper()
	return strings.Fields(sh(t, "docker", "--context", local, "ps", "-a", "--filter", filter, "--format", "{{.Names}}"))
}

// viaProxy sends a request for url to the local proxy, whatever *.localhost resolves to.
func viaProxy(t *testing.T, method, rawURL, body string) (int, string) {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	port := u.Port()
	if port == "" {
		port = "80"
	}
	req, err := http.NewRequest(method, "http://127.0.0.1:"+port+u.Path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = u.Host
	req.Header.Set("Origin", "http://"+u.Host) // Arcane rejects a cross-origin sign-in
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

func TestSwarmCreateServesArcaneOnTheProxyAndDeleteRemovesTheRoute(t *testing.T) {
	local := freshSwarm(t)
	global, err := config.LoadGlobal()
	if err != nil {
		t.Fatal(err)
	}
	proxyBefore := len(localContainers(t, local, "name=^devstack-proxy$")) > 0
	if code, _, errOut := run("swarm", "create", "--managers", "1", "--workers", "0"); code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}
	user, password := arcaneLogin(t)

	// AC1: the proxy URL serves the sign-in page and the saved login signs in.
	arcaneURL := stack.ArcaneProxyURL(global.Proxy.Port)
	if status, _ := viaProxy(t, http.MethodGet, arcaneURL+"/", ""); status != 200 {
		t.Errorf("sign-in page: %d", status)
	}
	login, _ := json.Marshal(map[string]string{"username": user, "password": password})
	if status, reply := viaProxy(t, http.MethodPost, arcaneURL+"/api/auth/login", string(login)); status != 200 || !strings.Contains(reply, `"requiresPasswordChange":false`) {
		t.Errorf("login %d: %s", status, reply)
	}

	// AC8: down in another project, a real Compose project with a container
	// to remove, leaves the proxy and the route working.
	t.Chdir(t.TempDir())
	project := stack.ProjectName(".")
	image := sh(t, "docker", "--context", local, "inspect", "--format", "{{.Config.Image}}", "devstack-arcane-route")
	up := exec.Command("docker", "--context", local, "compose", "-p", project, "-f", "-", "up", "--detach")
	up.Stdin = strings.NewReader(fmt.Sprintf(`{"services":{"probe":{"image":%q,"command":["sh","-c","exec tail -f /dev/null"]}}}`, image))
	if out, err := up.CombinedOutput(); err != nil {
		t.Fatalf("starting the probe project: %v\n%s", err, out)
	}
	t.Cleanup(func() { exec.Command("docker", "--context", local, "compose", "-p", project, "down").Run() })
	projectFilter := "label=com.docker.compose.project=" + project
	if len(localContainers(t, local, projectFilter)) == 0 {
		t.Fatal("the probe project has no container")
	}
	if code, _, errOut := run("down"); code != 0 {
		t.Fatalf("down exited %d: %s", code, errOut)
	}
	if left := localContainers(t, local, projectFilter); len(left) > 0 {
		t.Fatalf("down left the project's container: %v", left)
	}
	if status, _ := viaProxy(t, http.MethodGet, arcaneURL+"/", ""); status != 200 {
		t.Errorf("sign-in page after down: %d", status)
	}

	// AC9: delete removes the route, and the proxy if it wasn't there before,
	// even while the swarm context is the current one, and puts the user's
	// context back.
	sh(t, "docker", "context", "use", "devstack-swarm")
	if code, _, errOut := run("swarm", "delete"); code != 0 {
		t.Fatalf("delete exited %d: %s", code, errOut)
	}
	if current := sh(t, "docker", "context", "show"); current != local {
		t.Errorf("current context after delete = %q, want %q", current, local)
	}
	if left := localContainers(t, local, "name=^devstack-arcane-route$"); len(left) > 0 {
		t.Errorf("route left behind: %v", left)
	}
	if proxyAfter := len(localContainers(t, local, "name=^devstack-proxy$")) > 0; proxyAfter != proxyBefore {
		t.Errorf("proxy present = %v, was %v before", proxyAfter, proxyBefore)
	}
}

func TestSwarmCreateRerunSetsUpWhateverArcanePartIsMissing(t *testing.T) {
	local := freshSwarm(t)
	global, err := config.LoadGlobal()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"swarm", "create", "--managers", "1", "--workers", "1"}
	if code, _, errOut := run(args...); code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}
	_, password := arcaneLogin(t)
	proxyURL := stack.ArcaneProxyURL(global.Proxy.Port)
	assertSignsInAndNodesConnected := func(t *testing.T) {
		t.Helper()
		if _, again := arcaneLogin(t); again != password {
			t.Error("the saved password changed")
		}
		login, _ := json.Marshal(map[string]string{"username": "arcane", "password": password})
		if status, reply := viaProxy(t, http.MethodPost, proxyURL+"/api/auth/login", string(login)); status != 200 {
			t.Errorf("login with the saved password %d: %s", status, reply)
		}
		var nodes struct {
			Data []struct {
				Hostname string
				Agent    struct{ State string }
			}
		}
		arcaneGet(t, "/agents/0/swarm/nodes", &nodes)
		if len(nodes.Data) != 2 {
			t.Fatalf("swarm nodes = %+v", nodes.Data)
		}
		for _, n := range nodes.Data {
			if n.Agent.State != "connected" {
				t.Errorf("node %s agent state = %q", n.Hostname, n.Agent.State)
			}
		}
	}

	// AC10: a worker VM, the Arcane container on the manager and the proxy
	// route are all gone. The re-run brings every part back with the same
	// password, and the agents connect and are bound to their Swarm nodes.
	sh(t, "limactl", "delete", "--force", "devstack-swarm-worker-1")
	sh(t, "limactl", "shell", "devstack-swarm-manager-1", "sudo", "docker", "rm", "-f", "arcane")
	sh(t, "docker", "--context", local, "rm", "-f", "devstack-arcane-route")
	code, out, errOut := run(args...)
	if code != 0 {
		t.Fatalf("re-run exited %d: %s\n%s", code, errOut, out)
	}
	if got := sh(t, "limactl", "shell", "devstack-swarm-manager-1", "sudo", "docker", "ps", "--filter", "name=^arcane$", "--format", "{{.Names}}"); got != "arcane" {
		t.Errorf("Arcane container on the manager = %q", got)
	}
	if got := sh(t, "limactl", "shell", "devstack-swarm-worker-1", "sudo", "docker", "ps", "--filter", "name=^arcane-agent$", "--format", "{{.Names}}"); got != "arcane-agent" {
		t.Errorf("agent container on the recreated worker = %q", got)
	}
	if len(localContainers(t, local, "name=^devstack-arcane-route$")) == 0 {
		t.Error("the proxy route was not added again")
	}
	assertSignsInAndNodesConnected(t)

	// AC11: the manager's Arcane container and its data volume are gone, so the
	// new manager has an empty database. The re-run starts it with the same
	// saved password and every agent enrols again.
	sh(t, "limactl", "shell", "devstack-swarm-manager-1", "sudo", "docker", "rm", "-f", "arcane")
	sh(t, "limactl", "shell", "devstack-swarm-manager-1", "sudo", "docker", "volume", "rm", "arcane-data")
	code, out, errOut = run(args...)
	if code != 0 {
		t.Fatalf("re-run on an empty Arcane database exited %d: %s\n%s", code, errOut, out)
	}
	assertSignsInAndNodesConnected(t)

	// Only the agent container on a worker is gone, so Arcane still lists its
	// old agent. The re-run deletes that entry before enrolling the new agent,
	// else the Swarm node stays bound to the old, offline entry.
	sh(t, "limactl", "shell", "devstack-swarm-worker-1", "sudo", "docker", "rm", "-f", "arcane-agent")
	code, out, errOut = run(args...)
	if code != 0 {
		t.Fatalf("re-run after the agent container was removed exited %d: %s\n%s", code, errOut, out)
	}
	assertSignsInAndNodesConnected(t)
	assertOneArcaneEntryPerWorker(t)
}

func TestSwarmCreateRerunWithAnotherArcaneChoiceFailsAndChangesNothing(t *testing.T) {
	freshSwarm(t)
	if code, _, errOut := run("swarm", "create", "--managers", "1", "--workers", "0"); code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}
	before := sh(t, "limactl", "list", "--format", "{{.Name}} {{.Status}}")

	// AC12: --no-arcane on a cluster built with Arcane exits 1 and names both choices.
	code, _, errOut := run("swarm", "create", "--managers", "1", "--workers", "0", "--no-arcane")
	if code != 1 {
		t.Errorf("exit %d: %s", code, errOut)
	}
	for _, want := range []string{"with Arcane", "--no-arcane", "devstack swarm delete"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr lacks %q: %s", want, errOut)
		}
	}
	if after := sh(t, "limactl", "list", "--format", "{{.Name}} {{.Status}}"); after != before {
		t.Errorf("VMs changed:\n%s\n->\n%s", before, after)
	}
	if got := sh(t, "limactl", "shell", "devstack-swarm-manager-1", "sudo", "docker", "ps", "--filter", "name=^arcane$", "--format", "{{.Names}}"); got != "arcane" {
		t.Errorf("Arcane container after the refused re-run = %q", got)
	}
}

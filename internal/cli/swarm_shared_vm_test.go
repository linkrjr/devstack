//go:build swarm

package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// TestSwarmShared runs the tests that fit one default cluster (1 manager, 2
// workers, with Arcane) on a single cluster that sharedSwarm builds on first
// use. The subtests run in this order: the ones that only read it first, then
// the ones that break and repair it, and delete last, which consumes it. -run
// of one subtest builds the cluster on demand; -shuffle does not reorder them.
// Tests that need other create options keep freshSwarm.
func TestSwarmShared(t *testing.T) {
	t.Cleanup(dropSharedSwarm)
	broke := ""
	for _, c := range []struct {
		name   string
		test   func(*testing.T)
		breaks bool // a failure leaves the cluster broken
	}{
		{"DefaultBuildsAWorkingThreeNodeCluster", testSwarmCreateDefaultBuildsAWorkingThreeNodeCluster, false},
		{"EnrollsAnAgentOnEveryOtherNode", testSwarmCreateEnrollsAnAgentOnEveryOtherNodeAndArcaneListsEveryNodeAndItsContainers, false},
		{"StartsArcaneAndTheSavedLoginSignsIn", testSwarmCreateStartsArcaneOnTheFirstManagerAndTheSavedLoginSignsIn, false},
		{"ServesArcaneOnTheProxyAndDownLeavesTheRoute", testSwarmCreateServesArcaneOnTheProxyAndDownLeavesTheRoute, false},
		{"RerunWithOtherCountsFailsAndChangesNothing", testSwarmCreateRerunWithOtherCountsFailsAndChangesNothing, false},
		{"RerunWithAnotherArcaneChoiceFailsAndChangesNothing", testSwarmCreateRerunWithAnotherArcaneChoiceFailsAndChangesNothing, false},
		{"RerunIsANoOpThenRestoresADeletedWorker", testSwarmCreateRerunIsANoOpThenRestoresADeletedWorker, true},
		{"RerunSetsUpWhateverArcanePartIsMissing", testSwarmCreateRerunSetsUpWhateverArcanePartIsMissing, true},
		{"StopThenStartKeepsTheClusterAndItsServices", testSwarmStopThenStartKeepsTheClusterAndItsServices, true},
		{"StopThenStartBringsArcaneAndEveryAgentBackWithItsData", testSwarmStopThenStartBringsArcaneAndEveryAgentBackWithItsData, true},
		{"DeleteRemovesTheRouteAndTheSavedLogin", testSwarmDeleteRemovesTheRouteAndTheSavedArcaneLogin, false},
	} {
		if broke != "" {
			t.Run(c.name, func(t *testing.T) { t.Skipf("the shared cluster was left broken by %s", broke) })
			continue
		}
		if !t.Run(c.name, c.test) && c.breaks {
			broke = c.name
		}
	}
}

// swarmInfo is what the shared cluster's build leaves for the tests to check.
type swarmInfo struct {
	local       string // the user's docker context
	createOut   string // what swarm create printed
	proxyBefore bool   // the devstack proxy was running before the build
}

var shared struct {
	sync.Mutex
	info     swarmInfo
	built    bool
	buildErr string // why the build failed, so later tests don't build again
}

// requireNoSwarm fails when swarm VMs exist.
func requireNoSwarm(t *testing.T) {
	t.Helper()
	for _, n := range swarmVMs(t) {
		if strings.HasPrefix(n, "devstack-swarm-") {
			t.Fatalf("%s already exists: delete it before running this test", n)
		}
	}
}

// deleteSwarm removes every swarm VM, the devstack-swarm context, the Arcane
// route and the saved config, and makes the user's context current again.
func deleteSwarm(original string) {
	out, _ := exec.Command("limactl", "list", "--format", "{{.Name}}").Output()
	for _, n := range strings.Fields(string(out)) {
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
}

// sharedSwarm builds the shared default cluster when it doesn't exist and
// fails when it exists but isn't healthy. A build that failed is not retried:
// later calls skip.
func sharedSwarm(t *testing.T) swarmInfo {
	t.Helper()
	shared.Lock()
	defer shared.Unlock()
	if shared.buildErr != "" {
		t.Skipf("the shared swarm cluster could not be built: %s", shared.buildErr)
	}
	if !shared.built {
		original := sh(t, "docker", "context", "show")
		requireNoSwarm(t)
		proxyBefore := len(localContainers(t, original, "name=^devstack-proxy$")) > 0
		code, out, errOut := run("swarm", "create")
		if code != 0 {
			deleteSwarm(original)
			shared.buildErr = fmt.Sprintf("create exited %d: %s %s", code, out, errOut)
			t.Fatal(shared.buildErr)
		}
		shared.info = swarmInfo{local: original, createOut: out, proxyBefore: proxyBefore}
		shared.built = true
		return shared.info
	}
	out, err := exec.Command("docker", "--context", "devstack-swarm", "node", "ls", "--format", "{{.Hostname}} {{.Status}} {{.ManagerStatus}}").CombinedOutput()
	rows := strings.Split(strings.TrimSpace(string(out)), "\n")
	ready := 0
	for _, r := range rows {
		if strings.Contains(r, " Ready") {
			ready++
		}
	}
	if err != nil || len(rows) != 3 || ready != 3 {
		t.Fatalf("the shared swarm cluster is unhealthy (an earlier test broke it): %v %v", err, rows)
	}
	return shared.info
}

// dropSharedSwarm deletes the shared cluster if one was built, whatever state
// the tests left it in: deleteSwarm is safe to run on a cluster already gone.
func dropSharedSwarm() {
	shared.Lock()
	defer shared.Unlock()
	if shared.built {
		deleteSwarm(shared.info.local)
		shared.built = false
	}
}

func testSwarmCreateDefaultBuildsAWorkingThreeNodeCluster(t *testing.T) {
	local := sharedSwarm(t).local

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
	if after := sh(t, "docker", "context", "show"); after != local {
		t.Errorf("current context %q -> %q", local, after)
	}

	// AC5: a published service answers on 127.0.0.1 and spreads over nodes.
	d := func(args ...string) string {
		return sh(t, "docker", append([]string{"--context", "devstack-swarm"}, args...)...)
	}
	t.Cleanup(func() { exec.Command("docker", "--context", "devstack-swarm", "service", "rm", "web").Run() })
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

func testSwarmCreateEnrollsAnAgentOnEveryOtherNodeAndArcaneListsEveryNodeAndItsContainers(t *testing.T) {
	sharedSwarm(t)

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

func testSwarmCreateStartsArcaneOnTheFirstManagerAndTheSavedLoginSignsIn(t *testing.T) {
	out := sharedSwarm(t).createOut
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

func testSwarmCreateServesArcaneOnTheProxyAndDownLeavesTheRoute(t *testing.T) {
	local := sharedSwarm(t).local
	global, err := config.LoadGlobal()
	if err != nil {
		t.Fatal(err)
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

}

func testSwarmCreateRerunIsANoOpThenRestoresADeletedWorker(t *testing.T) {
	sharedSwarm(t)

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

func testSwarmStopThenStartKeepsTheClusterAndItsServices(t *testing.T) {
	sharedSwarm(t)
	d := func(args ...string) string {
		return sh(t, "docker", append([]string{"--context", "devstack-swarm"}, args...)...)
	}
	t.Cleanup(func() { exec.Command("docker", "--context", "devstack-swarm", "service", "rm", "web").Run() })
	d("service", "create", "--name", "web", "--replicas", "2", "nginx")

	// AC10, AC11: stop stops every VM, and stopping again is fine.
	for i := 0; i < 2; i++ {
		if code, _, errOut := run("swarm", "stop"); code != 0 {
			t.Fatalf("stop #%d exited %d: %s", i+1, code, errOut)
		}
	}
	for _, st := range vmStatuses(t) {
		if st != "Stopped" {
			t.Fatalf("statuses = %v", vmStatuses(t))
		}
	}

	// AC10, AC16: start brings every node back Ready.
	code, out, errOut := run("swarm", "start")
	t.Log(out)
	if code != 0 {
		t.Fatalf("start exited %d: %s", code, errOut)
	}
	for _, r := range nodeLs(t) {
		if !strings.Contains(r, " Ready") {
			t.Errorf("not ready: %s", r)
		}
	}
	deadline := time.Now().Add(5 * time.Minute)
	for {
		if got := d("service", "ls", "--filter", "name=web", "--format", "{{.Replicas}}"); got == "2/2" {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("replicas = %s", got)
		}
		time.Sleep(3 * time.Second)
	}
}

func testSwarmStopThenStartBringsArcaneAndEveryAgentBackWithItsData(t *testing.T) {
	sharedSwarm(t)
	global, err := config.LoadGlobal()
	if err != nil {
		t.Fatal(err)
	}
	user, password := arcaneLogin(t)

	// Something stored in Arcane before the stop: an enrollment token.
	var token struct{ Data struct{ ID string } }
	arcaneCall(t, http.MethodPost, "/enrollment-tokens", map[string]any{"name": "survives-restart", "maxUses": 1}, &token)
	if token.Data.ID == "" {
		t.Fatal("Arcane returned no enrollment token ID")
	}

	if code, _, errOut := run("swarm", "stop"); code != 0 {
		t.Fatalf("stop exited %d: %s", code, errOut)
	}
	for _, st := range vmStatuses(t) {
		if st != "Stopped" {
			t.Fatalf("statuses = %v", vmStatuses(t))
		}
	}

	// AC14: start returns once Arcane answers and every agent is connected.
	code, out, errOut := run("swarm", "start")
	t.Log(out)
	if code != 0 {
		t.Fatalf("start exited %d: %s", code, errOut)
	}
	assertArcaneSeesEveryNode(t)
	assertOneArcaneEntryPerWorker(t, "devstack-swarm-worker-1", "devstack-swarm-worker-2")

	// AC7: the route works again, and the saved login still signs in.
	arcaneURL := stack.ArcaneProxyURL(global.Proxy.Port)
	if status, _ := viaProxy(t, http.MethodGet, arcaneURL+"/", ""); status != 200 {
		t.Errorf("sign-in page: %d", status)
	}
	login, _ := json.Marshal(map[string]string{"username": user, "password": password})
	if status, reply := viaProxy(t, http.MethodPost, arcaneURL+"/api/auth/login", string(login)); status != 200 {
		t.Errorf("login %d: %s", status, reply)
	}

	// AC14: Arcane's data survived the stop and start.
	var stored struct{ Data struct{ Token string } }
	arcaneGet(t, "/enrollment-tokens/"+token.Data.ID+"/token", &stored)
	if stored.Data.Token == "" {
		t.Error("the enrollment token created before the stop is gone")
	}
}

func testSwarmDeleteRemovesTheRouteAndTheSavedArcaneLogin(t *testing.T) {
	s := sharedSwarm(t)
	local := s.local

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
	if proxyAfter := len(localContainers(t, local, "name=^devstack-proxy$")) > 0; proxyAfter != s.proxyBefore {
		t.Errorf("proxy present = %v, was %v before", proxyAfter, s.proxyBefore)
	}
	home, _ := os.UserHomeDir()
	if _, err := os.Stat(filepath.Join(home, ".config", "devstack", "arcane.json")); !os.IsNotExist(err) {
		t.Errorf("saved login: %v", err)
	}
}

func testSwarmCreateRerunSetsUpWhateverArcanePartIsMissing(t *testing.T) {
	local := sharedSwarm(t).local
	global, err := config.LoadGlobal()
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"swarm", "create"}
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
		if len(nodes.Data) != 3 {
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
	assertOneArcaneEntryPerWorker(t, "devstack-swarm-worker-1", "devstack-swarm-worker-2")
}

func testSwarmCreateRerunWithAnotherArcaneChoiceFailsAndChangesNothing(t *testing.T) {
	sharedSwarm(t)
	before := sh(t, "limactl", "list", "--format", "{{.Name}} {{.Status}}")

	// AC12: --no-arcane on a cluster built with Arcane exits 1 and names both choices.
	code, _, errOut := run("swarm", "create", "--no-arcane")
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

func testSwarmCreateRerunWithOtherCountsFailsAndChangesNothing(t *testing.T) {
	sharedSwarm(t)
	before := sh(t, "limactl", "list", "--format", "{{.Name}} {{.Status}}")
	code, _, errOut := run("swarm", "create", "--managers", "1", "--workers", "0")
	if code != 1 || !strings.Contains(errOut, "devstack swarm delete") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	if after := sh(t, "limactl", "list", "--format", "{{.Name}} {{.Status}}"); after != before {
		t.Errorf("VMs changed:\n%s\n->\n%s", before, after)
	}
}

//go:build swarm

package cli

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/stack"
)

// The tests in this file run on one default cluster (1 manager, 2 workers, with
// Arcane) that sharedSwarm builds on first use and deletes after the last test
// of the package. Go runs this file's tests first, so the cluster is built once
// unless a freshSwarm test deletes it in between. They only read the cluster or
// leave it healthy.

var shared struct {
	sync.Mutex
	original string // the user's docker context; set while the cluster exists
}

func init() { afterAll = append(afterAll, dropSharedSwarm) }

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
// fails when it exists but isn't healthy. It returns the user's docker context.
func sharedSwarm(t *testing.T) string {
	t.Helper()
	shared.Lock()
	defer shared.Unlock()
	if shared.original == "" {
		original := sh(t, "docker", "context", "show")
		requireNoSwarm(t)
		if code, out, errOut := run("swarm", "create"); code != 0 {
			deleteSwarm(original)
			t.Fatalf("create exited %d: %s %s", code, out, errOut)
		}
		shared.original = original
		return original
	}
	rows := nodeLs(t)
	ready := 0
	for _, r := range rows {
		if strings.Contains(r, " Ready") {
			ready++
		}
	}
	if len(rows) != 3 || ready != 3 {
		t.Fatalf("the shared swarm cluster is unhealthy (an earlier test broke it): %v", rows)
	}
	return shared.original
}

// dropSharedSwarm deletes the shared cluster if there is one.
func dropSharedSwarm() {
	shared.Lock()
	defer shared.Unlock()
	if shared.original != "" {
		deleteSwarm(shared.original)
		shared.original = ""
	}
}

func TestSwarmCreateDefaultBuildsAWorkingThreeNodeCluster(t *testing.T) {
	local := sharedSwarm(t)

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

func TestSwarmCreateEnrollsAnAgentOnEveryOtherNodeAndArcaneListsEveryNodeAndItsContainers(t *testing.T) {
	sharedSwarm(t)

	// AC2: an agent container on the workers, none on the manager, and each shows connected.
	for _, n := range []string{"devstack-swarm-worker-1", "devstack-swarm-worker-2"} {
		if name := sh(t, "limactl", "shell", n, "sudo", "docker", "ps", "--filter", "name=arcane-agent", "--format", "{{.Names}}"); name != "arcane-agent" {
			t.Errorf("%s container = %q", n, name)
		}
	}
	if name := sh(t, "limactl", "shell", "devstack-swarm-manager-1", "sudo", "docker", "ps", "--filter", "name=arcane-agent", "--format", "{{.Names}}"); name != "" {
		t.Errorf("agent on the manager: %q", name)
	}
	var agents struct {
		Data []struct {
			Name      string
			Connected *bool
		}
	}
	arcaneGet(t, "/agents?limit=100", &agents)
	connected := map[string]bool{}
	for _, a := range agents.Data {
		connected[a.Name] = a.Connected != nil && *a.Connected
	}
	for _, n := range []string{"devstack-swarm-worker-1", "devstack-swarm-worker-2"} {
		if !connected[n] {
			t.Errorf("agent %s not connected: %v", n, connected)
		}
	}

	// AC3: the Swarm view lists every node, and each node's containers can be listed.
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

func TestSwarmCreateRerunIsANoOpThenRestoresADeletedWorker(t *testing.T) {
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

//go:build swarm

package cli

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

// freshSwarm fails when swarm VMs exist, and schedules the full cleanup.
func freshSwarm(t *testing.T) {
	t.Helper()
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
		exec.Command("docker", "context", "rm", "--force", "devstack-swarm").Run()
		if home, err := os.UserHomeDir(); err == nil {
			os.Remove(filepath.Join(home, ".config", "devstack", "swarm.json"))
		}
	})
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

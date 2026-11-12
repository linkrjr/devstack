//go:build swarm

package cli

import (
	"strings"
	"testing"
	"time"
)

func vmStatuses(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, row := range strings.Split(sh(t, "limactl", "list", "--format", "{{.Name}} {{.Status}}"), "\n") {
		if strings.HasPrefix(row, "devstack-swarm-") {
			out = append(out, strings.Fields(row)[1])
		}
	}
	return out
}

func TestSwarmStopThenStartKeepsTheClusterAndItsServices(t *testing.T) {
	freshSwarm(t)
	if code, out, errOut := run("swarm", "create", "--workers", "1"); code != 0 {
		t.Fatalf("create exited %d: %s %s", code, out, errOut)
	}
	d := func(args ...string) string {
		return sh(t, "docker", append([]string{"--context", "devstack-swarm"}, args...)...)
	}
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

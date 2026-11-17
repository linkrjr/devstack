package swarm

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

// fake answers runner calls from a map keyed by the space-joined args and
// records every call.
type fake struct {
	out   map[string]string
	err   map[string]error
	calls []string
}

func (f *fake) run(_ context.Context, args ...string) (string, error) {
	key := strings.Join(args, " ")
	f.calls = append(f.calls, key)
	return f.out[key], f.err[key]
}

func (f *fake) called(prefix string) bool {
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func vmJSON(name, status string, cpus int, memGiB int) string {
	return fmt.Sprintf(`{"name":%q,"status":%q,"cpus":%d,"memory":%d}`+"\n", name, status, cpus, memGiB<<30)
}

const nodeLs = "shell devstack-swarm-manager-1 sudo docker node ls --format {{.Hostname}} {{.Status}}"

func newCluster(t *testing.T, lima, docker *fake) *Cluster {
	t.Helper()
	return &Cluster{Lima: lima.run, Docker: docker.run, ShapePath: filepath.Join(t.TempDir(), "swarm.json")}
}

// recordShape records a cluster without Arcane, as an older devstack did.
func (c *Cluster) recordShape(managers, workers int) error {
	return c.recordCluster(record{Shape: Shape{managers, workers}})
}

func TestCheckLimaFailsWithInstallHintWhenLimactlIsMissing(t *testing.T) {
	err := checkLima(context.Background(), func(string) (string, error) { return "", errors.New("not found") }, nil)
	if err == nil || !strings.Contains(err.Error(), "brew install lima") {
		t.Errorf("err = %v", err)
	}
}

func TestCheckLimaFailsWithUpgradeHintWhenLimaIsOlderThanOne(t *testing.T) {
	f := &fake{out: map[string]string{"--version": "limactl version 0.23.2\n"}}
	err := checkLima(context.Background(), func(string) (string, error) { return "limactl", nil }, f.run)
	if err == nil || !strings.Contains(err.Error(), "brew upgrade lima") {
		t.Errorf("err = %v", err)
	}
}

func TestCheckLimaPassesForLimaOneOrNewer(t *testing.T) {
	for _, v := range []string{"limactl version 1.0.0", "limactl version 2.3.0", "limactl version 1.0.0-beta.1"} {
		f := &fake{out: map[string]string{"--version": v}}
		if err := checkLima(context.Background(), func(string) (string, error) { return "limactl", nil }, f.run); err != nil {
			t.Errorf("%s: %v", v, err)
		}
	}
}

func TestStatusPrintsNoSwarmClusterWhenNoSwarmVMExists(t *testing.T) {
	lima := &fake{out: map[string]string{"list --json": vmJSON("default", "Running", 4, 4)}}
	var out strings.Builder
	if err := newCluster(t, lima, &fake{}).Status(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "no swarm cluster" {
		t.Errorf("out = %q", out.String())
	}
}

func TestStatusPrintsOneRowPerNodeWithVMSwarmCPUsAndMemory(t *testing.T) {
	lima := &fake{out: map[string]string{
		"list --json": vmJSON("devstack-swarm-manager-1", "Running", 2, 2) +
			vmJSON("devstack-swarm-worker-1", "Running", 2, 2) +
			vmJSON("devstack-swarm-worker-2", "Stopped", 4, 8),
		nodeLs: "devstack-swarm-manager-1 Ready\ndevstack-swarm-worker-1 Ready\ndevstack-swarm-worker-2 Down\n",
	}}
	var out strings.Builder
	if err := newCluster(t, lima, &fake{}).Status(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	want := [][]string{
		{"NAME", "ROLE", "VM", "SWARM", "CPUS", "MEMORY"},
		{"devstack-swarm-manager-1", "manager", "running", "ready", "2", "2GiB"},
		{"devstack-swarm-worker-1", "worker", "running", "ready", "2", "2GiB"},
		{"devstack-swarm-worker-2", "worker", "stopped", "down", "4", "8GiB"},
		{"context:", "devstack-swarm"},
	}
	if len(lines) != len(want) {
		t.Fatalf("got %d lines:\n%s", len(lines), out.String())
	}
	for i, w := range want {
		if got := strings.Fields(lines[i]); strings.Join(got, " ") != strings.Join(w, " ") {
			t.Errorf("line %d = %q, want %q", i, got, w)
		}
	}
}

func TestStatusShowsMissingNodesFromRecordedShapeAsNotJoined(t *testing.T) {
	lima := &fake{out: map[string]string{
		"list --json": vmJSON("devstack-swarm-manager-1", "Running", 2, 2),
		nodeLs:        "devstack-swarm-manager-1 Ready\n",
	}}
	c := newCluster(t, lima, &fake{})
	if err := c.recordShape(1, 2); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := c.Status(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"devstack-swarm-worker-1", "devstack-swarm-worker-2"} {
		var row string
		for _, l := range strings.Split(out.String(), "\n") {
			if strings.HasPrefix(l, w) {
				row = l
			}
		}
		if f := strings.Fields(row); len(f) < 4 || f[2] != "missing" || strings.Join(f[3:5], " ") != "not joined" {
			t.Errorf("row for %s = %q", w, row)
		}
	}
}

func TestStatusShowsEveryNodeDownWhenNoManagerIsRunning(t *testing.T) {
	lima := &fake{out: map[string]string{
		"list --json": vmJSON("devstack-swarm-manager-1", "Stopped", 2, 2) + vmJSON("devstack-swarm-worker-1", "Running", 2, 2),
	}}
	var out strings.Builder
	if err := newCluster(t, lima, &fake{}).Status(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if lima.called("shell") {
		t.Errorf("queried a VM although no manager runs: %v", lima.calls)
	}
	if n := strings.Count(out.String(), " down "); n != 2 {
		t.Errorf("down cells = %d:\n%s", n, out.String())
	}
}

func TestStatusShowsStoppedVMAsDownEvenWhenNodeLsReportsReady(t *testing.T) {
	lima := &fake{out: map[string]string{
		"list --json": vmJSON("devstack-swarm-manager-1", "Running", 2, 2) + vmJSON("devstack-swarm-worker-1", "Stopped", 2, 2),
		nodeLs:        "devstack-swarm-manager-1 Ready\ndevstack-swarm-worker-1 Ready\n",
	}}
	var out strings.Builder
	if err := newCluster(t, lima, &fake{}).Status(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	for _, row := range strings.Split(out.String(), "\n") {
		if f := strings.Fields(row); len(f) > 3 && f[0] == "devstack-swarm-worker-1" && f[3] != "down" {
			t.Errorf("row = %q", row)
		}
	}
}

func TestStatusShowsRunningNodeAbsentFromNodeLsAsNotJoined(t *testing.T) {
	lima := &fake{out: map[string]string{
		"list --json": vmJSON("devstack-swarm-manager-1", "Running", 2, 2) + vmJSON("devstack-swarm-worker-1", "Running", 2, 2),
		nodeLs:        "devstack-swarm-manager-1 Ready\n",
	}}
	var out strings.Builder
	if err := newCluster(t, lima, &fake{}).Status(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "not joined") {
		t.Errorf("out:\n%s", out.String())
	}
}

func TestStatusDerivesExpectedNodesFromExistingVMsWhenNoShapeIsRecorded(t *testing.T) {
	lima := &fake{out: map[string]string{
		"list --json": vmJSON("devstack-swarm-manager-1", "Stopped", 2, 2) + vmJSON("devstack-swarm-worker-2", "Stopped", 2, 2),
	}}
	var out strings.Builder
	if err := newCluster(t, lima, &fake{}).Status(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "devstack-swarm-worker-1") {
		t.Errorf("worker-1 row missing:\n%s", out.String())
	}
}

func TestShapeRoundTripsThroughRecordShape(t *testing.T) {
	c := newCluster(t, &fake{}, &fake{})
	if err := c.recordShape(3, 4); err != nil {
		t.Fatal(err)
	}
	s, ok, err := c.loadShape()
	if err != nil || !ok || s.Managers != 3 || s.Workers != 4 {
		t.Errorf("shape = %+v ok=%v err=%v", s, ok, err)
	}
}

func TestDeletePrintsNoSwarmClusterAndRemovesNothingWhenNothingExists(t *testing.T) {
	lima, docker := &fake{}, &fake{}
	var out strings.Builder
	if err := newCluster(t, lima, docker).Delete(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "no swarm cluster" || lima.called("delete") || docker.called("context rm") {
		t.Errorf("out=%q lima=%v docker=%v", out.String(), lima.calls, docker.calls)
	}
}

func TestDeleteRemovesLeftoverContextAndShapeWhenNoSwarmVMExists(t *testing.T) {
	docker := &fake{out: map[string]string{"context ls --quiet": "default\ndevstack-swarm\n"}}
	c := newCluster(t, &fake{}, docker)
	if err := c.recordShape(1, 1); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := c.Delete(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := c.loadShape(); ok || !docker.called("context rm --force devstack-swarm") || strings.Contains(out.String(), "no swarm cluster") {
		t.Errorf("out=%q docker=%v", out.String(), docker.calls)
	}
}

func TestDeleteSucceedsWhenCurrentDockerContextCannotBeRead(t *testing.T) {
	docker := &fake{out: map[string]string{"context ls --quiet": "devstack-swarm\n"}, err: map[string]error{"context show": errors.New("docker: not found")}}
	if err := newCluster(t, twoVMs(), docker).Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Errorf("err = %v", err)
	}
}

func twoVMs() *fake {
	return &fake{out: map[string]string{
		"list --json": vmJSON("devstack-swarm-manager-1", "Running", 2, 2) + vmJSON("devstack-swarm-worker-1", "Stopped", 2, 2),
	}}
}

func TestDeleteForceDeletesEveryNodeVM(t *testing.T) {
	lima := twoVMs()
	if err := newCluster(t, lima, &fake{}).Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"devstack-swarm-manager-1", "devstack-swarm-worker-1"} {
		if !lima.called("delete --force " + n) {
			t.Errorf("%s not deleted: %v", n, lima.calls)
		}
	}
}

func TestDeleteRemovesTheDockerContext(t *testing.T) {
	docker := &fake{out: map[string]string{"context ls --quiet": "devstack-swarm\n", "context show": "orbstack\n"}}
	if err := newCluster(t, twoVMs(), docker).Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if !docker.called("context rm --force devstack-swarm") {
		t.Errorf("docker calls: %v", docker.calls)
	}
	if docker.called("context use") {
		t.Errorf("switched context although another one is current: %v", docker.calls)
	}
}

func TestDeleteSwitchesToDefaultContextWhenSwarmContextIsCurrent(t *testing.T) {
	docker := &fake{out: map[string]string{"context ls --quiet": "devstack-swarm\n", "context show": "devstack-swarm\n"}}
	if err := newCluster(t, twoVMs(), docker).Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	use, rm := -1, -1
	for i, c := range docker.calls {
		switch c {
		case "context use default":
			use = i
		case "context rm --force devstack-swarm":
			rm = i
		}
	}
	if use < 0 || rm < 0 || use > rm {
		t.Errorf("docker calls: %v", docker.calls)
	}
}

func TestDeleteErrorNamesTheNodeAndTheLimactlMessage(t *testing.T) {
	lima := twoVMs()
	lima.err = map[string]error{"delete --force devstack-swarm-worker-1": errors.New("exit 1: disk busy")}
	err := newCluster(t, lima, &fake{}).Delete(context.Background(), &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "devstack-swarm-worker-1") || !strings.Contains(err.Error(), "disk busy") {
		t.Errorf("err = %v", err)
	}
}

func TestDeleteRemovesTheRecordedShape(t *testing.T) {
	c := newCluster(t, twoVMs(), &fake{})
	if err := c.recordShape(1, 1); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := c.loadShape(); ok {
		t.Error("shape still recorded after delete")
	}
}

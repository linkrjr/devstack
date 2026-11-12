package swarm

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	m1 = "devstack-swarm-manager-1"
	w1 = "devstack-swarm-worker-1"
	w2 = "devstack-swarm-worker-2"
)

// stopSim is a simLima that also understands `limactl stop`.
type stopSim struct{ *simLima }

func (s stopSim) run(ctx context.Context, args ...string) (string, error) {
	if args[0] == "stop" {
		s.calls = append(s.calls, strings.Join(args, " "))
		s.vms[args[len(args)-1]] = "Stopped"
		return "", nil
	}
	return s.simLima.run(ctx, args...)
}

// clusterWith builds a three node cluster (1 manager, 2 workers) whose VMs have
// the given statuses; absent names are missing.
func clusterWith(t *testing.T, status map[string]string) (*simLima, *Cluster) {
	t.Helper()
	lima := newSim()
	for _, n := range []string{m1, w1, w2} {
		if st, ok := status[n]; ok {
			lima.vms[n] = st
			lima.order = append(lima.order, n)
			lima.joined[n] = true
		}
	}
	c := &Cluster{Lima: stopSim{lima}.run, Docker: (&fake{}).run, ShapePath: filepath.Join(t.TempDir(), "swarm.json"), PollEvery: time.Millisecond}
	if err := c.RecordShape(1, 2); err != nil {
		t.Fatal(err)
	}
	return lima, c
}

func allStopped() map[string]string {
	return map[string]string{m1: "Stopped", w1: "Stopped", w2: "Stopped"}
}

func TestStopStopsWorkersFirstAndManagersLast(t *testing.T) {
	lima, c := clusterWith(t, map[string]string{m1: "Running", w1: "Running", w2: "Running"})
	if err := c.Stop(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if !(lima.index("stop --tty=false "+w2) < lima.index("stop --tty=false "+w1) && lima.index("stop --tty=false "+w1) < lima.index("stop --tty=false "+m1) && lima.index("stop --tty=false "+w2) >= 0) {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestStopOnAnAlreadyStoppedClusterStopsNothingAndSucceeds(t *testing.T) {
	lima, c := clusterWith(t, allStopped())
	if err := c.Stop(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if lima.called("stop") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestStopPrintsNoSwarmClusterWhenNoVMExists(t *testing.T) {
	lima, c := clusterWith(t, nil)
	var out strings.Builder
	if err := c.Stop(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "no swarm cluster" || lima.called("stop") {
		t.Errorf("out = %q calls = %v", out.String(), lima.calls)
	}
}

func TestStopStopsOnlyTheRunningNodesWhenSomeVMsAreMissing(t *testing.T) {
	lima, c := clusterWith(t, map[string]string{m1: "Running", w1: "Running"})
	if err := c.Stop(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if lima.vms[m1] != "Stopped" || lima.vms[w1] != "Stopped" {
		t.Errorf("vms = %v", lima.vms)
	}
}

func TestStopKeepsTheDockerContextAndVMs(t *testing.T) {
	lima, c := clusterWith(t, map[string]string{m1: "Running", w1: "Running", w2: "Running"})
	docker := &fake{}
	c.Docker = docker.run
	if err := c.Stop(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if lima.called("delete") || len(docker.calls) != 0 {
		t.Errorf("lima = %v docker = %v", lima.calls, docker.calls)
	}
}

func TestStopErrorNamesTheNodeAndTheLimactlMessage(t *testing.T) {
	lima, c := clusterWith(t, map[string]string{m1: "Running", w1: "Running", w2: "Running"})
	c.Lima = func(ctx context.Context, args ...string) (string, error) {
		if args[0] == "stop" && args[len(args)-1] == w1 {
			return "", context.DeadlineExceeded
		}
		return stopSim{lima}.run(ctx, args...)
	}
	err := c.Stop(context.Background(), &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), w1) || !strings.Contains(err.Error(), "deadline") {
		t.Errorf("err = %v", err)
	}
}

func TestStartFailsSuggestingCreateWhenNoVMExists(t *testing.T) {
	lima, c := clusterWith(t, nil)
	err := c.Start(context.Background(), time.Second, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "devstack swarm create") || lima.called("start") {
		t.Errorf("err = %v calls = %v", err, lima.calls)
	}
}

func TestStartStartsManagersBeforeWorkers(t *testing.T) {
	lima, c := clusterWith(t, allStopped())
	if err := c.Start(context.Background(), time.Second, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	i1, i2, i3 := lima.index("start --tty=false "+m1), lima.index("start --tty=false "+w1), lima.index("start --tty=false "+w2)
	if i1 < 0 || !(i1 < i2 && i2 < i3) {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestStartSkipsVMsThatAreAlreadyRunning(t *testing.T) {
	lima, c := clusterWith(t, map[string]string{m1: "Running", w1: "Stopped", w2: "Running"})
	if err := c.Start(context.Background(), time.Second, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if lima.called("start --tty=false "+m1) || lima.called("start --tty=false "+w2) || !lima.called("start --tty=false "+w1) {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestStartOnARunningClusterPrintsTheStatusAndStartsNothing(t *testing.T) {
	lima, c := clusterWith(t, map[string]string{m1: "Running", w1: "Running", w2: "Running"})
	var out strings.Builder
	if err := c.Start(context.Background(), time.Second, &out); err != nil {
		t.Fatal(err)
	}
	if lima.called("start") || !strings.Contains(out.String(), "NAME") {
		t.Errorf("out = %q calls = %v", out.String(), lima.calls)
	}
}

func TestStartWaitsUntilEveryNodeIsReady(t *testing.T) {
	lima, c := clusterWith(t, allStopped())
	lima.notReady[w1] = true
	lima.healAfter = 3
	if err := c.Start(context.Background(), 2*time.Second, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if lima.lsCalls < 3 {
		t.Errorf("node ls polled %d times", lima.lsCalls)
	}
}

func TestStartPrintsTheStatusTableWhenEveryNodeIsReady(t *testing.T) {
	_, c := clusterWith(t, allStopped())
	var out strings.Builder
	if err := c.Start(context.Background(), time.Second, &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "context: devstack-swarm") {
		t.Errorf("out = %q", out.String())
	}
}

func TestStartFailsNamingNodesNotReadyWithinTheTimeoutAndLeavesVMsRunning(t *testing.T) {
	lima, c := clusterWith(t, allStopped())
	lima.notReady[w2] = true
	err := c.Start(context.Background(), 20*time.Millisecond, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), w2) || !strings.Contains(err.Error(), "devstack swarm status") || strings.Contains(err.Error(), w1) {
		t.Fatalf("err = %v", err)
	}
	if lima.called("stop") || lima.called("delete") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestStartWithMissingNodesStartsTheExistingOnesThenFailsNamingTheMissing(t *testing.T) {
	lima, c := clusterWith(t, map[string]string{m1: "Stopped", w2: "Stopped"})
	err := c.Start(context.Background(), time.Second, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), w1) || !strings.Contains(err.Error(), "devstack swarm create") || strings.Contains(err.Error(), w2) {
		t.Fatalf("err = %v", err)
	}
	if lima.vms[m1] != "Running" || lima.vms[w2] != "Running" {
		t.Errorf("vms = %v", lima.vms)
	}
}

func TestStartErrorNamesTheNodeAndTheLimactlMessage(t *testing.T) {
	lima, c := clusterWith(t, allStopped())
	lima.failOn = "start --tty=false " + w1
	err := c.Start(context.Background(), time.Second, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), w1) || !strings.Contains(err.Error(), "boom") {
		t.Errorf("err = %v", err)
	}
}

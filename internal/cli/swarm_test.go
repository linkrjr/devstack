package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
	"github.com/linkrjr/infrastructure/internal/swarm"
)

// fakeSwarm stubs the Lima check and the cluster, and counts the calls.
func fakeSwarm(t *testing.T, limaErr error) (limaChecks, clusterCalls *int) {
	t.Helper()
	limaChecks, clusterCalls = new(int), new(int)
	oldLima, oldNew := checkLima, newSwarm
	checkLima = func(context.Context) error { *limaChecks++; return limaErr }
	newSwarm = func() (swarmCluster, error) { return countingCluster{clusterCalls}, nil }
	checkDocker = func(context.Context) error { return errors.New("docker is not running") }
	t.Cleanup(func() { checkLima, newSwarm, checkDocker = oldLima, oldNew, stack.CheckDocker })
	return
}

type countingCluster struct{ calls *int }

// createdWith records the options of the last Create call.
var createdWith swarm.Options

func (c countingCluster) Create(_ context.Context, o swarm.Options, _ io.Writer) error {
	*c.calls++
	createdWith = o
	return nil
}

// startedWith records the timeout of the last Start call.
var startedWith time.Duration

func (c countingCluster) Start(_ context.Context, timeout time.Duration, _ io.Writer) error {
	*c.calls++
	startedWith = timeout
	return nil
}

func (c countingCluster) Stop(context.Context, io.Writer) error { *c.calls++; return nil }

func (c countingCluster) Status(context.Context, io.Writer) error { *c.calls++; return nil }
func (c countingCluster) Delete(context.Context, io.Writer) error { *c.calls++; return nil }

var _ swarmCluster = (*swarm.Cluster)(nil)

func TestSwarmSubcommandsFailWithLimaHintBeforeDoingAnything(t *testing.T) {
	_, calls := fakeSwarm(t, errors.New("limactl is not installed: run `brew install lima`"))
	for _, sub := range []string{"create", "start", "stop", "status", "delete"} {
		code, _, errOut := run("swarm", sub)
		if code != 1 || !strings.HasPrefix(errOut, "devstack: ") || !strings.Contains(errOut, "brew install lima") {
			t.Errorf("%s: code=%d stderr=%q", sub, code, errOut)
		}
	}
	if *calls != 0 {
		t.Errorf("cluster used %d times despite the failed Lima check", *calls)
	}
}

func TestSwarmStatusRunsWithoutALocalDockerDaemon(t *testing.T) {
	_, calls := fakeSwarm(t, nil)
	if code, _, errOut := run("swarm", "status"); code != 0 || *calls != 1 {
		t.Errorf("code=%d calls=%d stderr=%q", code, *calls, errOut)
	}
}

func TestSwarmDeleteRunsTheClusterDelete(t *testing.T) {
	_, calls := fakeSwarm(t, nil)
	if code, _, errOut := run("swarm", "delete"); code != 0 || *calls != 1 {
		t.Errorf("code=%d calls=%d stderr=%q", code, *calls, errOut)
	}
}

func TestSwarmWithoutSubcommandFailsWithUsage(t *testing.T) {
	fakeSwarm(t, nil)
	code, _, errOut := run("swarm")
	if code != 1 || !strings.Contains(errOut, "create|start|stop|status|delete") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestSwarmUnknownSubcommandFails(t *testing.T) {
	fakeSwarm(t, nil)
	code, _, errOut := run("swarm", "nope")
	if code != 1 || !strings.Contains(errOut, `unknown swarm command "nope"`) {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestSwarmCreateWithoutFlagsUsesTheDefaults(t *testing.T) {
	_, calls := fakeSwarm(t, nil)
	if code, _, errOut := run("swarm", "create"); code != 0 || *calls != 1 {
		t.Fatalf("code=%d calls=%d stderr=%q", code, *calls, errOut)
	}
	want := swarm.Options{Managers: 1, Workers: 2, CPUs: 2, Memory: "2GiB", Disk: "20GiB", Timeout: 10 * time.Minute}
	if createdWith != want {
		t.Errorf("options = %+v", createdWith)
	}
}

func TestSwarmCreatePassesTheFlagsToTheCluster(t *testing.T) {
	fakeSwarm(t, nil)
	code, _, errOut := run("swarm", "create", "--managers", "3", "--workers", "0", "--cpus", "4", "--memory", "512MiB", "--disk", "10GiB", "--timeout", "30s")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	want := swarm.Options{Managers: 3, Workers: 0, CPUs: 4, Memory: "512MiB", Disk: "10GiB", Timeout: 30 * time.Second}
	if createdWith != want {
		t.Errorf("options = %+v", createdWith)
	}
}

func TestSwarmCreateWithAnUnknownFlagFailsWithUsage(t *testing.T) {
	_, calls := fakeSwarm(t, nil)
	code, _, errOut := run("swarm", "create", "--nope")
	if code != 1 || !strings.HasPrefix(errOut, "devstack: usage: devstack swarm create") || *calls != 0 {
		t.Errorf("code=%d calls=%d stderr=%q", code, *calls, errOut)
	}
}

func TestSwarmStartWithoutFlagsUsesATenMinuteTimeout(t *testing.T) {
	_, calls := fakeSwarm(t, nil)
	if code, _, errOut := run("swarm", "start"); code != 0 || *calls != 1 {
		t.Fatalf("code=%d calls=%d stderr=%q", code, *calls, errOut)
	}
	if startedWith != 10*time.Minute {
		t.Errorf("timeout = %s", startedWith)
	}
}

func TestSwarmStartPassesTheTimeoutFlag(t *testing.T) {
	fakeSwarm(t, nil)
	if code, _, errOut := run("swarm", "start", "--timeout", "45s"); code != 0 || startedWith != 45*time.Second {
		t.Errorf("code=%d timeout=%s stderr=%q", code, startedWith, errOut)
	}
}

func TestSwarmStartWithAnUnknownFlagFailsWithUsage(t *testing.T) {
	_, calls := fakeSwarm(t, nil)
	code, _, errOut := run("swarm", "start", "--nope")
	if code != 1 || !strings.HasPrefix(errOut, "devstack: usage: devstack swarm start") || *calls != 0 {
		t.Errorf("code=%d calls=%d stderr=%q", code, *calls, errOut)
	}
}

func TestSwarmStopRunsTheClusterStop(t *testing.T) {
	_, calls := fakeSwarm(t, nil)
	if code, _, errOut := run("swarm", "stop"); code != 0 || *calls != 1 {
		t.Errorf("code=%d calls=%d stderr=%q", code, *calls, errOut)
	}
}

func TestSwarmUsageListsTheSwarmCommand(t *testing.T) {
	_, out, _ := run("help")
	if !strings.Contains(out, "swarm") {
		t.Errorf("usage = %q", out)
	}
}

func TestSwarmCreateWithNoArcaneAsksForAClusterWithoutArcane(t *testing.T) {
	fakeSwarm(t, nil)
	if code, _, errOut := run("swarm", "create", "--no-arcane"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if !createdWith.NoArcane {
		t.Errorf("options = %+v", createdWith)
	}
}

func TestSwarmCreateUsageMentionsNoArcane(t *testing.T) {
	fakeSwarm(t, nil)
	_, _, errOut := run("swarm", "create", "--nope")
	if !strings.Contains(errOut, "[--no-arcane]") {
		t.Errorf("stderr = %q", errOut)
	}
}

func TestDefaultSwarmClusterRoutesArcaneThroughTheDevstackProxy(t *testing.T) {
	cluster, err := newSwarm()
	if err != nil {
		t.Fatal(err)
	}
	c, ok := cluster.(*swarm.Cluster)
	if !ok || c.AddRoute == nil || c.RemoveRoute == nil || c.HasRoute == nil {
		t.Errorf("cluster = %#v, want the proxy route wired", cluster)
	}
}

func TestDefaultSwarmClusterPrintsTheProxyURLOnTheConfiguredPort(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("proxy:\n  port: 8080\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := config.GlobalPath
	config.GlobalPath = func() (string, error) { return path, nil }
	t.Cleanup(func() { config.GlobalPath = old })
	cluster, err := newSwarm()
	if err != nil {
		t.Fatal(err)
	}
	c := cluster.(*swarm.Cluster)
	if c.ProxyURL == nil {
		t.Fatal("ProxyURL is not wired")
	}
	if url, err := c.ProxyURL(); err != nil || url != "http://arcane.swarm.localhost:8080" {
		t.Errorf("url = %q err = %v", url, err)
	}
}

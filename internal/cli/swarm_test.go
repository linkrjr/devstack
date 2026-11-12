package cli

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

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

func TestSwarmCreateStartAndStopAreNotImplementedYet(t *testing.T) {
	fakeSwarm(t, nil)
	for _, sub := range []string{"create", "start", "stop"} {
		code, _, errOut := run("swarm", sub)
		if code != 1 || !strings.Contains(errOut, "not implemented yet") {
			t.Errorf("%s: code=%d stderr=%q", sub, code, errOut)
		}
	}
}

func TestSwarmUsageListsTheSwarmCommand(t *testing.T) {
	_, out, _ := run("help")
	if !strings.Contains(out, "swarm") {
		t.Errorf("usage = %q", out)
	}
}

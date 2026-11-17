package swarm

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// stoppedArcaneCluster is a stopped three node cluster built with Arcane, with
// its login saved and every agent connected.
func stoppedArcaneCluster(t *testing.T, route *fakeRoute) (*simLima, *Cluster) {
	t.Helper()
	lima, c := clusterWith(t, allStopped())
	c.LimaStdin = lima.runStdin
	c.ArcanePath = c.ShapePath + ".arcane"
	c.Probe = func(context.Context, string) error { return nil }
	c.Arcane = &fakeArcane{lima: lima, listed: map[string]bool{w1: true, w2: true}}
	if route != nil {
		c.AddRoute, c.RemoveRoute, c.HasRoute = route.add, route.remove, route.has
	}
	if err := c.recordCluster(record{Shape: Shape{1, 2}, Arcane: true}); err != nil {
		t.Fatal(err)
	}
	if err := c.saveArcane(ArcaneLogin{Username: arcaneUser, Password: "pw", APIKey: "arc_key", EncryptionKey: "enc"}); err != nil {
		t.Fatal(err)
	}
	return lima, c
}

func startWith(c *Cluster, timeout time.Duration) (string, error) {
	var out strings.Builder
	err := c.Start(context.Background(), timeout, &out)
	return out.String(), err
}

func TestStartWaitsUntilArcaneAnswers(t *testing.T) {
	_, c := stoppedArcaneCluster(t, nil)
	probes := 0
	c.Probe = func(context.Context, string) error {
		if probes++; probes < 3 {
			return errors.New("connection refused")
		}
		return nil
	}
	if _, err := startWith(c, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if probes != 3 {
		t.Errorf("probes = %d", probes)
	}
}

func TestStartFailsNamingArcaneAndSuggestingStatusWhenItNeverAnswers(t *testing.T) {
	_, c := stoppedArcaneCluster(t, nil)
	c.Probe = func(context.Context, string) error { return errors.New("connection refused") }
	_, err := startWith(c, 30*time.Millisecond)
	for _, want := range []string{"Arcane", m1, ArcaneDirectURL, "connection refused", "devstack swarm status"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
	if err != nil && strings.Contains(err.Error(), "devstack swarm create") {
		t.Errorf("err suggests create: %v", err)
	}
}

func TestStartWaitsUntilEveryAgentShowsConnected(t *testing.T) {
	_, c := stoppedArcaneCluster(t, nil)
	api := c.Arcane.(*fakeArcane)
	api.listed = nil
	api.connectAt = 3
	api.lima.calls = append(api.lima.calls, "shell "+w1+" sudo docker run getarcaneapp/agent:latest", "shell "+w2+" sudo docker run getarcaneapp/agent:latest")
	if _, err := startWith(c, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if api.listCalls != 3 {
		t.Errorf("list calls = %d", api.listCalls)
	}
}

func TestStartFailsNamingOnlyTheNodesWhoseAgentDoesNotConnectAndSuggestingStatus(t *testing.T) {
	_, c := stoppedArcaneCluster(t, nil)
	c.Arcane.(*fakeArcane).listed = map[string]bool{w1: true, w2: false}
	_, err := startWith(c, 60*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), w2) || strings.Contains(err.Error(), w1) || !strings.Contains(err.Error(), "devstack swarm status") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "devstack swarm create") {
		t.Errorf("err suggests create: %v", err)
	}
}

func TestStartLeavesTheVMsRunningWhenArcaneIsNotUp(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	c.Probe = func(context.Context, string) error { return errors.New("connection refused") }
	_, _ = startWith(c, 30*time.Millisecond)
	if lima.called("stop") || lima.called("delete") || lima.vms[m1] != "Running" {
		t.Errorf("calls = %v", lima.calls)
	}
}

// stuckArcane reports the agents of stuck nodes as not connected until a new
// enrollment token has been asked for them.
type stuckArcane struct {
	*fakeArcane
	stuck map[string]bool
}

func (s *stuckArcane) ConnectedAgents(ctx context.Context, apiKey string) (map[string]bool, error) {
	s.listCalls++
	connected := map[string]bool{w1: true, w2: true}
	for node := range s.stuck {
		connected[node] = false
		for _, asked := range s.tokenFor {
			if asked == node {
				connected[node] = true
			}
		}
	}
	return connected, nil
}

func TestStartEnrollsAgainAnAgentThatDoesNotReconnect(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	api := &stuckArcane{fakeArcane: &fakeArcane{lima: lima}, stuck: map[string]bool{w2: true}}
	c.Arcane = api
	if _, err := startWith(c, time.Second); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(api.tokenFor, ","); got != w2 {
		t.Errorf("tokens for %q", got)
	}
	if !lima.called("shell "+w2+" sudo docker rm -f "+arcaneAgentName) || !lima.called("shell "+w2+" sudo docker run") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestStartBindsTheSwarmNodesAgainAfterEnrollingAnAgentAgain(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	api := &stuckArcane{fakeArcane: &fakeArcane{lima: lima}, stuck: map[string]bool{w1: true}}
	c.Arcane = api
	if _, err := startWith(c, time.Second); err != nil {
		t.Fatal(err)
	}
	if api.reconciled == 0 {
		t.Error("nodes were not bound to their agents")
	}
}

func TestStartEnrollsNoAgentAgainWhenEveryAgentReconnects(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	if _, err := startWith(c, time.Second); err != nil {
		t.Fatal(err)
	}
	api := c.Arcane.(*fakeArcane)
	if len(api.tokenFor) != 0 || api.reconciled != 0 || lima.called("shell "+w1+" sudo docker rm") {
		t.Errorf("tokens=%v reconciled=%d calls=%v", api.tokenFor, api.reconciled, lima.calls)
	}
}

func TestStartAddsTheArcaneRoute(t *testing.T) {
	route := &fakeRoute{}
	_, c := stoppedArcaneCluster(t, route)
	out, err := startWith(c, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if route.added != 1 || route.port != 3552 || !strings.Contains(out, "http://arcane.swarm.localhost") {
		t.Errorf("added = %d port = %d output:\n%s", route.added, route.port, out)
	}
}

func TestStartSucceedsWithAWarningNamingTheDirectURLWhenTheRouteCannotBeAdded(t *testing.T) {
	route := &fakeRoute{addErr: errors.New("Cannot connect to the Docker daemon")}
	_, c := stoppedArcaneCluster(t, route)
	out, err := startWith(c, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "devstack: warning:") || !strings.Contains(out, "http://127.0.0.1:3552") {
		t.Errorf("output:\n%s", out)
	}
}

func TestStartAddsTheRouteEvenWhenArcaneDoesNotAnswer(t *testing.T) {
	route := &fakeRoute{}
	_, c := stoppedArcaneCluster(t, route)
	c.Probe = func(context.Context, string) error { return errors.New("connection refused") }
	_, _ = startWith(c, 30*time.Millisecond)
	if route.added != 1 {
		t.Errorf("added = %d", route.added)
	}
}

func TestStartOnANoArcaneClusterTouchesNeitherArcaneNorTheRoute(t *testing.T) {
	route := &fakeRoute{}
	lima, c := stoppedArcaneCluster(t, route)
	if err := c.recordCluster(record{Shape: Shape{1, 2}}); err != nil {
		t.Fatal(err)
	}
	c.Probe = func(context.Context, string) error { return errors.New("must not be probed") }
	if _, err := startWith(c, time.Second); err != nil {
		t.Fatal(err)
	}
	api := c.Arcane.(*fakeArcane)
	if route.added != 0 || api.listCalls != 0 || lima.called("shell "+w1+" sudo docker") {
		t.Errorf("added=%d list=%d calls=%v", route.added, api.listCalls, lima.calls)
	}
}

func TestStartFailsNamingTheLoginFileWhenAnArcaneClusterHasNoSavedLogin(t *testing.T) {
	_, c := stoppedArcaneCluster(t, nil)
	if err := os.Remove(c.ArcanePath); err != nil {
		t.Fatal(err)
	}
	_, err := startWith(c, time.Second)
	if err == nil || !strings.Contains(err.Error(), c.ArcanePath) {
		t.Errorf("err = %v", err)
	}
}

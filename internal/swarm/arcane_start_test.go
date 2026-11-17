package swarm

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

const (
	statusAdvice = "devstack swarm status"
	createAdvice = "devstack swarm create"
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
	// Three while waiting, one more from the status start ends with.
	if probes != 4 {
		t.Errorf("probes = %d", probes)
	}
}

func TestStartPrintsThePasswordExactlyOnce(t *testing.T) {
	_, c := stoppedArcaneCluster(t, nil)
	out, err := startWith(c, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, savedLogin(t, c).Password); n != 1 {
		t.Errorf("password printed %d times:\n%s", n, out)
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
	api.lima.setContainer(w1, arcaneAgentName, "running")
	api.lima.setContainer(w2, arcaneAgentName, "running")
	if _, err := startWith(c, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	// Three while waiting, one more from the status start ends with.
	if api.listCalls != 4 {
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

// notListedArcane lists no agent on the nodes in missing, whatever happens.
type notListedArcane struct {
	*fakeArcane
	missing map[string]bool
}

func (n *notListedArcane) ConnectedAgents(context.Context, string) (map[string]bool, error) {
	n.listCalls++
	agents := map[string]bool{w1: true, w2: true}
	for node := range n.missing {
		delete(agents, node)
	}
	return agents, nil
}

// agentStates answers the docker ps that looks for the agent container on a
// node with the state given for it; other calls go to next.
func agentStates(next func(context.Context, ...string) (string, error), states map[string]string) func(context.Context, ...string) (string, error) {
	return func(ctx context.Context, args ...string) (string, error) {
		if len(args) > 4 && args[0] == "shell" && args[2] == "sudo" && args[3] == "docker" && args[4] == "ps" {
			return states[args[1]], nil
		}
		return next(ctx, args...)
	}
}

func TestStartLeavesEveryAgentAloneWhenArcaneCannotListThem(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	api := c.Arcane.(*fakeArcane)
	api.listed = nil
	api.listErr = errors.New("Arcane answered 401 Unauthorized")
	_, err := startWith(c, 60*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "401 Unauthorized") {
		t.Fatalf("err = %v", err)
	}
	if len(api.tokenFor) != 0 || lima.called("shell "+w1+" sudo docker rm") || lima.called("shell "+w2+" sudo docker rm") || lima.called("shell "+w2+" sudo docker volume rm") {
		t.Errorf("tokens=%v calls=%v", api.tokenFor, lima.calls)
	}
}

func TestStartEnrollsAgainOnlyTheAgentArcaneDoesNotListAtAll(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	api := &notListedArcane{fakeArcane: &fakeArcane{lima: lima}, missing: map[string]bool{w2: true}}
	c.Arcane = api
	_, _ = startWith(c, 100*time.Millisecond)
	if got := strings.Join(api.tokenFor, ","); got != w2 {
		t.Errorf("tokens for %q", got)
	}
	if lima.called("shell " + w1 + " sudo docker rm") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestStartDeletesTheStaleAgentEntriesOfTheStuckNodeBeforeRemovingItsAgentContainer(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	api := &stuckArcane{fakeArcane: &fakeArcane{lima: lima, entries: map[string][]string{w1: {"6"}, w2: {"7", "9"}}}, stuck: map[string]bool{w2: true}}
	c.Arcane = api
	if _, err := startWith(c, 100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(api.deleted, ","); got != "7,9" {
		t.Errorf("deleted entries %q", got)
	}
	del, rm := lima.index("arcane delete 9"), lima.index("shell "+w2+" sudo docker rm")
	if del < 0 || rm < del {
		t.Errorf("delete=%d rm=%d calls=%v", del, rm, lima.calls)
	}
}

func TestStartRemovesNothingWhenAStaleAgentEntryCannotBeDeleted(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	api := &stuckArcane{fakeArcane: &fakeArcane{lima: lima, entries: map[string][]string{w2: {"7"}}, deleteErr: errors.New("Arcane answered 500")}, stuck: map[string]bool{w2: true}}
	c.Arcane = api
	_, err := startWith(c, 100*time.Millisecond)
	for _, want := range []string{w2, "delete the old Arcane agent entry", "Arcane answered 500", statusAdvice} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
	if len(api.tokenFor) != 0 || lima.called("shell "+w2+" sudo docker rm") || lima.called("shell "+w2+" sudo docker volume rm") || lima.called("shell "+w2+" sudo docker run") {
		t.Errorf("tokens = %v calls = %v", api.tokenFor, lima.calls)
	}
}

func TestStartKeepsTheAgentWhenTheEnrollmentTokenCannotBeCreated(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	c.Arcane = &stuckArcane{fakeArcane: &fakeArcane{lima: lima, tokenErr: errors.New("Arcane answered 500")}, stuck: map[string]bool{w2: true}}
	_, err := startWith(c, 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), w2) {
		t.Fatalf("err = %v", err)
	}
	if lima.called("shell "+w2+" sudo docker rm") || lima.called("shell "+w2+" sudo docker volume rm") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestStartKeepsTheAgentWhenTheNewImageCannotBePulled(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	c.Arcane = &stuckArcane{fakeArcane: &fakeArcane{lima: lima}, stuck: map[string]bool{w2: true}}
	lima.failOn = "shell " + w2 + " sudo docker pull"
	_, err := startWith(c, 100*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), w2) {
		t.Fatalf("err = %v", err)
	}
	if lima.called("shell "+w2+" sudo docker rm") || lima.called("shell "+w2+" sudo docker volume rm") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestStartSuggestsStatusNotCreateWhenEveryStepAfterArcaneAnswersFails(t *testing.T) {
	for name, tc := range map[string]struct {
		prepare func(*simLima, *Cluster)
		want    string
	}{
		"the enrollment token": {func(l *simLima, c *Cluster) {
			c.Arcane = &stuckArcane{fakeArcane: &fakeArcane{lima: l, tokenErr: errors.New("Arcane answered 500")}, stuck: map[string]bool{w2: true}}
		}, "enrollment token"},
		"the image pull": {func(l *simLima, c *Cluster) {
			c.Arcane = &stuckArcane{fakeArcane: &fakeArcane{lima: l}, stuck: map[string]bool{w2: true}}
			l.failOn = "shell " + w2 + " sudo docker pull"
		}, "pull"},
		"the agent removal": {func(l *simLima, c *Cluster) {
			c.Arcane = &stuckArcane{fakeArcane: &fakeArcane{lima: l}, stuck: map[string]bool{w2: true}}
			l.failOn = "shell " + w2 + " sudo docker rm"
		}, "remove"},
		"the agent start": {func(l *simLima, c *Cluster) {
			c.Arcane = &stuckArcane{fakeArcane: &fakeArcane{lima: l}, stuck: map[string]bool{w2: true}}
			l.failOn = "shell " + w2 + " sudo docker run"
		}, "start the Arcane agent"},
		"the node binding": {func(l *simLima, c *Cluster) {
			c.Arcane = &stuckArcane{fakeArcane: &fakeArcane{lima: l, reconcileErr: errors.New("Arcane answered 500")}, stuck: map[string]bool{w2: true}}
		}, "bind"},
		"the saved login": {func(l *simLima, c *Cluster) {
			if err := os.Remove(c.ArcanePath); err != nil {
				t.Fatal(err)
			}
		}, "saved login"},
	} {
		t.Run(name, func(t *testing.T) {
			lima, c := stoppedArcaneCluster(t, nil)
			tc.prepare(lima, c)
			_, err := startWith(c, 200*time.Millisecond)
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), statusAdvice) || strings.Contains(err.Error(), createAdvice) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

func TestStartStartsAnExitedAgentInsteadOfEnrollingItAgain(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	c.Lima = agentStates(c.Lima, map[string]string{w1: "running", w2: "exited"})
	if _, err := startWith(c, time.Second); err != nil {
		t.Fatal(err)
	}
	api := c.Arcane.(*fakeArcane)
	if !lima.called("shell "+w2+" sudo docker start "+arcaneAgentName) || len(api.tokenFor) != 0 || lima.called("shell "+w1+" sudo docker start") {
		t.Errorf("tokens=%v calls=%v", api.tokenFor, lima.calls)
	}
}

func TestStartEnrollsAgainAnAgentStillDownAfterItWasStarted(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	c.Lima = agentStates(c.Lima, map[string]string{w1: "running", w2: "exited"})
	c.Arcane = &stuckArcane{fakeArcane: &fakeArcane{lima: lima}, stuck: map[string]bool{w2: true}}
	if _, err := startWith(c, time.Second); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Arcane.(*stuckArcane).tokenFor, ","); got != w2 || !lima.called("shell "+w2+" sudo docker start "+arcaneAgentName) {
		t.Errorf("tokens for %q, calls = %v", got, lima.calls)
	}
}

func TestStartGivesEveryAgentTheSameGraceBeforeEnrollingAnyAgain(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	c.Lima = agentStates(c.Lima, map[string]string{w1: "restarting", w2: "paused"})
	api := &stuckArcane{fakeArcane: &fakeArcane{lima: lima}, stuck: map[string]bool{w1: true, w2: true}}
	c.Arcane = api
	if _, err := startWith(c, time.Second); err != nil {
		t.Fatal(err)
	}
	if lima.called("shell "+w1+" sudo docker start") || lima.called("shell "+w2+" sudo docker start") || len(api.tokenFor) != 2 {
		t.Errorf("tokens=%v calls=%v", api.tokenFor, lima.calls)
	}
}

// delayedArcane shows a stuck agent as connected only once delay has passed
// since its enrollment token was asked for.
type delayedArcane struct {
	*fakeArcane
	delay time.Duration
	asked time.Time
}

func (d *delayedArcane) EnrollmentToken(ctx context.Context, apiKey, node string) (string, error) {
	d.asked = time.Now()
	return d.fakeArcane.EnrollmentToken(ctx, apiKey, node)
}

func (d *delayedArcane) ConnectedAgents(context.Context, string) (map[string]bool, error) {
	back := !d.asked.IsZero() && time.Since(d.asked) >= d.delay
	return map[string]bool{w1: true, w2: back}, nil
}

func TestStartEndsWithinTheTimeEvenWhenTheNodesStayUnboundAfterAnAgentIsEnrolledAgain(t *testing.T) {
	lima, c := stoppedArcaneCluster(t, nil)
	c.Arcane = &delayedArcane{fakeArcane: &fakeArcane{lima: lima, unbound: []UnboundNode{{ID: "n1", State: "pending"}}, unboundFor: 1 << 30}, delay: 200 * time.Millisecond}
	const timeout = time.Second
	began := time.Now()
	_, err := startWith(c, timeout)
	if err == nil || !strings.Contains(err.Error(), statusAdvice) {
		t.Fatalf("err = %v", err)
	}
	if took := time.Since(began); took > timeout+100*time.Millisecond {
		t.Errorf("start took %s, more than the %s timeout", took, timeout)
	}
}

func TestStartAddsTheRouteOnTheRecordedLocalContextWhileTheSwarmContextIsCurrent(t *testing.T) {
	route := &fakeRoute{}
	_, c := stoppedArcaneCluster(t, route)
	c.Docker = (&fake{out: map[string]string{"context show": ContextName + "\n"}}).run
	if err := c.recordCluster(record{Shape: Shape{1, 2}, Arcane: true, LocalContext: "orbstack"}); err != nil {
		t.Fatal(err)
	}
	if _, err := startWith(c, time.Second); err != nil {
		t.Fatal(err)
	}
	if route.added != 1 || route.addedOn != "orbstack" {
		t.Errorf("added = %d on %q", route.added, route.addedOn)
	}
}

func TestStartTreatsASavedLoginAsProofOfArcaneWhenTheRecordIsMissing(t *testing.T) {
	route := &fakeRoute{}
	_, c := stoppedArcaneCluster(t, route)
	if err := os.Remove(c.ShapePath); err != nil {
		t.Fatal(err)
	}
	if _, err := startWith(c, time.Second); err != nil {
		t.Fatal(err)
	}
	if api := c.Arcane.(*fakeArcane); route.added != 1 || api.listCalls == 0 {
		t.Errorf("added = %d list calls = %d", route.added, api.listCalls)
	}
}

func TestStartTouchesNoArcaneWhenTheRecordAndTheSavedLoginAreBothMissing(t *testing.T) {
	route := &fakeRoute{}
	_, c := stoppedArcaneCluster(t, route)
	if err := os.Remove(c.ShapePath); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(c.ArcanePath); err != nil {
		t.Fatal(err)
	}
	c.Probe = func(context.Context, string) error { return errors.New("must not be probed") }
	if _, err := startWith(c, time.Second); err != nil {
		t.Fatal(err)
	}
	if route.added != 0 {
		t.Errorf("added = %d", route.added)
	}
}

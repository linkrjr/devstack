package swarm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	worker1 = "devstack-swarm-worker-1"
	worker2 = "devstack-swarm-worker-2"
	// managerAddr is the user-v2 address newSim gives every node.
	managerURL = "http://192.168.104.7:3552"
)

// fakeArcane stands in for the Arcane API. An agent connects as soon as its
// container has been started on the simulated node, unless it is held back.
type fakeArcane struct {
	lima         *simLima
	tokenFor     []string        // node names a token was asked for
	listsAtToken []int           // list calls made so far each time a token was asked for
	apiKeys      []string        // API keys the calls were made with
	hold         map[string]bool // nodes whose agent never connects
	stuck        map[string]bool // nodes whose agent stays listed, not connected, until a new token is asked for the node
	tokenErr     error
	listCalls    int
	connectAt    int // the list call from which agents show connected; 0 = at once

	reconciled       int // how many times the nodes were bound to their agents
	listsAtReconcile int // list calls made before the first reconcile
	reconcileErr     error
	unbound          []UnboundNode // what the reconcile calls up to unboundFor report as unbound
	unboundFor       int
	listErr          error // what every agent list call fails with
	listErrFrom      int   // the list call from which listErr applies; 0 = every call
	listed           map[string]bool

	entries   map[string][]string // IDs of the agent entries Arcane lists under each node name
	deleted   []string            // IDs of the agent entries deleted
	idsErr    error               // what looking up an agent's entries fails with
	deleteErr error               // what deleting an agent entry fails with
}

func (f *fakeArcane) AgentIDs(_ context.Context, _, name string) ([]string, error) {
	f.lima.calls = append(f.lima.calls, "arcane list "+name)
	return f.entries[name], f.idsErr
}

func (f *fakeArcane) DeleteAgent(_ context.Context, _, id string) error {
	f.lima.calls = append(f.lima.calls, "arcane delete "+id)
	if f.deleteErr != nil {
		return f.deleteErr
	}
	f.deleted = append(f.deleted, id)
	return nil
}

func (f *fakeArcane) ReconcileNodes(_ context.Context, apiKey string) ([]UnboundNode, error) {
	f.reconciled++
	f.apiKeys = append(f.apiKeys, apiKey)
	if f.reconciled == 1 {
		f.listsAtReconcile = f.listCalls
	}
	if f.reconciled <= f.unboundFor {
		return f.unbound, f.reconcileErr
	}
	return nil, f.reconcileErr
}

func (f *fakeArcane) EnrollmentToken(_ context.Context, apiKey, node string) (string, error) {
	f.tokenFor = append(f.tokenFor, node)
	f.listsAtToken = append(f.listsAtToken, f.listCalls)
	delete(f.stuck, node)
	f.apiKeys = append(f.apiKeys, apiKey)
	if f.tokenErr != nil {
		return "", f.tokenErr
	}
	return "arc_etkn_" + node, nil
}

func (f *fakeArcane) ConnectedAgents(_ context.Context, apiKey string) (map[string]bool, error) {
	f.listCalls++
	f.apiKeys = append(f.apiKeys, apiKey)
	if f.listErr != nil && f.listCalls >= f.listErrFrom {
		return nil, f.listErr
	}
	if f.listed != nil {
		return f.listed, nil
	}
	connected := map[string]bool{}
	if f.listCalls < f.connectAt {
		return connected, nil
	}
	for node := range f.lima.agentNodes() {
		connected[node] = !f.hold[node] && !f.stuck[node]
	}
	return connected, nil
}

// agentNodes lists the nodes on which an Arcane agent container is running.
func (s *simLima) agentNodes() map[string]bool {
	nodes := map[string]bool{}
	for n, containers := range s.containers {
		if containers[arcaneAgentName] == "running" {
			nodes[n] = true
		}
	}
	return nodes
}

func (s *simLima) runOn(node, image string) string {
	for _, c := range s.calls {
		if strings.HasPrefix(c, "shell "+node+" sudo docker run") && strings.Contains(c, image) {
			return c
		}
	}
	return ""
}

func TestWaitAgentsReportsAnAgentNotConnectedWhenOnlyTheLastPollsFail(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	lima.setContainer(worker1, arcaneAgentName, "running")
	api := c.Arcane.(*fakeArcane)
	api.stuck = map[string]bool{worker1: true}
	api.listErr, api.listErrFrom = errors.New("timeout"), 3
	err := c.waitAgents(context.Background(), ArcaneLogin{}, []string{worker1}, 30*time.Millisecond)
	if !errors.Is(err, errAgentNotConnected) {
		t.Errorf("err = %v", err)
	}
}

func TestCreateAsksArcaneForOneEnrollmentTokenPerOtherNodeUsingTheSavedAPIKey(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	api := c.Arcane.(*fakeArcane)
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(api.tokenFor, ","); got != worker1+","+worker2 {
		t.Errorf("tokens for %q", got)
	}
	if key := savedLogin(t, c).APIKey; api.apiKeys[0] != key {
		t.Errorf("api key = %q, want %q", api.apiKeys[0], key)
	}
}

func TestCreateStartsAnAgentOnEveryOtherManagerAndWorkerButNotOnTheFirstManager(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	o := defaults()
	o.Managers = 3
	if err := c.Create(context.Background(), o, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	got := lima.agentNodes()
	for _, n := range []string{"devstack-swarm-manager-2", "devstack-swarm-manager-3", worker1, worker2} {
		if !got[n] {
			t.Errorf("no agent on %s", n)
		}
	}
	if got[manager1] || len(got) != 4 {
		t.Errorf("agents on %v", got)
	}
}

func TestCreatePullsTheAgentImageOnTheNodeBeforeStartingTheAgent(t *testing.T) {
	lima := newSim()
	if _, err := createWithArcane(t, createCluster(t, lima, &fake{})); err != nil {
		t.Fatal(err)
	}
	pull := lima.index("shell " + worker1 + " sudo docker pull ghcr.io/getarcaneapp/agent:latest")
	run := lima.index("shell " + worker1 + " sudo docker run")
	if pull < 0 || run < pull {
		t.Errorf("pull=%d run=%d calls=%v", pull, run, lima.calls)
	}
}

func TestCreateRunsTheAgentAsAPlainRestartingContainerWithTheDockerSocketAndADataVolume(t *testing.T) {
	lima := newSim()
	if _, err := createWithArcane(t, createCluster(t, lima, &fake{})); err != nil {
		t.Fatal(err)
	}
	run := lima.runOn(worker1, "getarcaneapp/agent:latest")
	for _, want := range []string{" -d ", "--name arcane-agent", "--restart unless-stopped", "-v /var/run/docker.sock:/var/run/docker.sock", "-v arcane-agent-data:/app/data", "ghcr.io/getarcaneapp/agent:latest"} {
		if !strings.Contains(run, want) {
			t.Errorf("docker run lacks %q: %s", want, run)
		}
	}
}

func TestCreateGivesTheAgentItsManagerAddressAndTokenThroughAnEnvFileOnStdin(t *testing.T) {
	lima := newSim()
	if _, err := createWithArcane(t, createCluster(t, lima, &fake{})); err != nil {
		t.Fatal(err)
	}
	run := lima.runOn(worker2, "getarcaneapp/agent:latest")
	if !strings.Contains(run, "--env-file /dev/stdin") {
		t.Errorf("docker run does not read an env file from stdin: %s", run)
	}
	for _, want := range []string{"ARCANE_AGENT=true\n", "ARCANE_MANAGER_API_URL=" + managerURL + "\n", "ARCANE_AGENT_TOKEN=arc_etkn_" + worker2 + "\n"} {
		if !strings.Contains(lima.stdins[run], want) {
			t.Errorf("stdin lacks %q:\n%s", want, lima.stdins[run])
		}
	}
}

func TestCreateKeepsTheEnrollmentTokensOutOfEveryLimactlAndDockerArgument(t *testing.T) {
	lima, docker := newSim(), &fake{}
	if _, err := createWithArcane(t, createCluster(t, lima, docker)); err != nil {
		t.Fatal(err)
	}
	for _, call := range append(lima.calls, docker.calls...) {
		if strings.Contains(call, "arc_etkn_") {
			t.Errorf("enrollment token in argv: %s", call)
		}
	}
}

func TestCreateStartsTheAgentsOnlyAfterTheManagerContainerIsRunning(t *testing.T) {
	lima := newSim()
	if _, err := createWithArcane(t, createCluster(t, lima, &fake{})); err != nil {
		t.Fatal(err)
	}
	managerRun := lima.index("shell " + manager1 + " sudo docker run")
	agentPull := lima.index("shell " + worker1 + " sudo docker pull ghcr.io/getarcaneapp/agent")
	if managerRun < 0 || agentPull < managerRun {
		t.Errorf("managerRun=%d agentPull=%d", managerRun, agentPull)
	}
}

func TestCreateWaitsUntilEveryAgentShowsConnected(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	api := c.Arcane.(*fakeArcane)
	api.connectAt = 3
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	if api.listsAtReconcile != 3 {
		t.Errorf("list calls before binding = %d", api.listsAtReconcile)
	}
}

func TestCreateFailsNamingTheNodeWhenTheEnrollmentTokenCannotBeCreated(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	c.Arcane.(*fakeArcane).tokenErr = errors.New("401 unauthorized")
	_, err := createWithArcane(t, c)
	for _, want := range []string{worker1, "enrollment token", "401 unauthorized", "devstack swarm create"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
	if len(lima.agentNodes()) != 0 {
		t.Errorf("started agents: %v", lima.agentNodes())
	}
}

func TestCreateFailsNamingTheNodeAndThePullWhenTheAgentImageCannotBePulled(t *testing.T) {
	lima := newSim()
	lima.failOn = "shell " + worker1 + " sudo docker pull"
	_, err := createWithArcane(t, createCluster(t, lima, &fake{}))
	for _, want := range []string{worker1, "pull", "agent image", "boom", "devstack swarm create"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
}

func TestCreateFailsNamingTheNodeAndTheStartWhenTheAgentCannotBeStarted(t *testing.T) {
	lima := newSim()
	lima.failOn = "shell " + worker2 + " sudo docker run"
	_, err := createWithArcane(t, createCluster(t, lima, &fake{}))
	for _, want := range []string{worker2, "start", "agent", "boom", "devstack swarm create"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
}

func TestCreateFailsNamingEveryNodeWhoseAgentNeverConnects(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	c.Arcane.(*fakeArcane).hold = map[string]bool{worker1: true, worker2: true}
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	err := c.Create(context.Background(), o, &strings.Builder{})
	for _, want := range []string{worker1, worker2, "connect", "devstack swarm create"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
}

func TestCreateNamesOnlyTheNodesWhoseAgentDidNotConnect(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	c.Arcane.(*fakeArcane).hold = map[string]bool{worker2: true}
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	err := c.Create(context.Background(), o, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), worker2) || strings.Contains(err.Error(), worker1) {
		t.Errorf("err = %v", err)
	}
}

func TestCreateLeavesTheSwarmNodesReadyWhenAnAgentCannotBeStarted(t *testing.T) {
	lima := newSim()
	lima.failOn = "shell " + worker1 + " sudo docker run"
	c := createCluster(t, lima, &fake{})
	_, _ = createWithArcane(t, c)
	if pending, err := c.notReady(context.Background()); err != nil || len(pending) != 0 {
		t.Errorf("pending=%v err=%v", pending, err)
	}
	if lima.called("delete") || lima.called("stop") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateWithNoArcaneEnrollsNoAgent(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	api := c.Arcane.(*fakeArcane)
	if err := c.Create(context.Background(), noArcane(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if len(api.tokenFor) != 0 || api.listCalls != 0 || api.reconciled != 0 || len(lima.agentNodes()) != 0 {
		t.Errorf("tokens=%v list=%d reconciled=%d agents=%v", api.tokenFor, api.listCalls, api.reconciled, lima.agentNodes())
	}
}

func TestCreateOfASingleManagerEnrollsNoAgentAndCallsNoArcaneAPI(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	api := c.Arcane.(*fakeArcane)
	o := defaults()
	o.Workers = 0
	if err := c.Create(context.Background(), o, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if len(api.tokenFor) != 0 || api.listCalls != 0 || api.reconciled != 0 {
		t.Errorf("tokens=%v list=%d reconciled=%d", api.tokenFor, api.listCalls, api.reconciled)
	}
}

func TestCreateBindsTheAgentsToTheirSwarmNodesOnceEveryAgentIsConnected(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	api := c.Arcane.(*fakeArcane)
	api.connectAt = 3
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	if api.reconciled != 1 || api.listsAtReconcile != 3 {
		t.Errorf("reconciled=%d after %d list calls", api.reconciled, api.listsAtReconcile)
	}
}

func TestCreateFailsNamingTheFirstManagerWhenTheAgentsCannotBeBoundToTheirNodes(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	c.Arcane.(*fakeArcane).reconcileErr = errors.New("500 internal")
	_, err := createWithArcane(t, c)
	for _, want := range []string{manager1, "bind", "500 internal", "devstack swarm create"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
	if lima.called("delete") || lima.called("stop") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateFailsNamingTheUnboundNodeAndItsStateWhenArcaneLeavesASwarmNodeWithoutItsAgent(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	api := c.Arcane.(*fakeArcane)
	api.unbound, api.unboundFor = []UnboundNode{{ID: "swarmnode42", State: "ambiguous"}}, 1000
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	err := c.Create(context.Background(), o, &strings.Builder{})
	for _, want := range []string{"bind", "swarmnode42", "ambiguous", "devstack swarm create"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
}

func TestCreateNamesTheVMOfTheUnboundSwarmNodeWhenItsIDResolves(t *testing.T) {
	lima := newSim()
	lima.swarmIDs = map[string]string{manager1: "swarmnode41", worker1: "swarmnode42"}
	c := createCluster(t, lima, &fake{})
	api := c.Arcane.(*fakeArcane)
	api.unbound, api.unboundFor = []UnboundNode{{ID: "swarmnode42", State: "none"}}, 1000
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	err := c.Create(context.Background(), o, &strings.Builder{})
	for _, want := range []string{"cannot set up Arcane on " + worker1, "bind", worker1 + " is none"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
	if err != nil && strings.Contains(err.Error(), "swarmnode42") {
		t.Errorf("err %v shows the raw Swarm ID", err)
	}
}

func TestCreateBindsAgainUntilArcaneHasBoundEverySwarmNode(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	api := c.Arcane.(*fakeArcane)
	api.unbound, api.unboundFor = []UnboundNode{{ID: "swarmnode42", State: "none"}}, 2
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	if api.reconciled != 3 {
		t.Errorf("reconciled = %d", api.reconciled)
	}
}

func TestCreateSaysTheAgentIsNotListedWhenArcaneNeverListsIt(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	c.Arcane.(*fakeArcane).listed = map[string]bool{worker1: true}
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	err := c.Create(context.Background(), o, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), worker2) || !strings.Contains(err.Error(), "not listed") || strings.Contains(err.Error(), "<nil>") {
		t.Errorf("err = %v", err)
	}
}

func TestCreateSaysTheAgentIsListedButNotConnectedWhenItNeverConnects(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	c.Arcane.(*fakeArcane).hold = map[string]bool{worker2: true}
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	err := c.Create(context.Background(), o, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "listed but not connected") || strings.Contains(err.Error(), "<nil>") {
		t.Errorf("err = %v", err)
	}
}

func TestCreateEndsTheAgentWaitWithTheLastArcaneErrorWhenTheAgentListFailsForTheWholeWait(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	c.Arcane.(*fakeArcane).listErr = errors.New("502 bad gateway")
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	err := c.Create(context.Background(), o, &strings.Builder{})
	for _, want := range []string{worker1, worker2, "502 bad gateway"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
}

func TestEnrollAgentSetsUpOneNodeWithTheLoginAndManagerURLItIsGiven(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	login := ArcaneLogin{Username: "arcane", APIKey: "arc_given"}
	if err := c.enrollAgent(context.Background(), login, worker1, "http://10.0.0.5:3552", &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	run := lima.runOn(worker1, "getarcaneapp/agent:latest")
	if !strings.Contains(lima.stdins[run], "ARCANE_MANAGER_API_URL=http://10.0.0.5:3552\n") {
		t.Errorf("stdin = %q", lima.stdins[run])
	}
	if got := c.Arcane.(*fakeArcane).apiKeys; len(got) != 1 || got[0] != "arc_given" {
		t.Errorf("api keys = %v", got)
	}
}

func TestHTTPArcaneCreatesAnEnrollmentTokenNamedAfterTheNodeWithTheAPIKey(t *testing.T) {
	var gotKey, gotBody, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotPath = r.Header.Get("X-Api-Key"), r.URL.Path
		buf := make([]byte, 200)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		w.Write([]byte(`{"data":{"id":"1","token":"arc_etkn_abc"},"success":true}`))
	}))
	defer srv.Close()
	tok, err := httpArcane{baseURL: srv.URL}.EnrollmentToken(context.Background(), "arc_key", worker1)
	if err != nil || tok != "arc_etkn_abc" {
		t.Fatalf("token=%q err=%v", tok, err)
	}
	if gotKey != "arc_key" || gotPath != "/api/enrollment-tokens" || !strings.Contains(gotBody, `"name":"`+worker1+`"`) {
		t.Errorf("key=%q path=%q body=%q", gotKey, gotPath, gotBody)
	}
}

func TestHTTPArcaneFailsWithTheStatusWhenTheTokenRequestIsRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "bad key", http.StatusUnauthorized)
	}))
	defer srv.Close()
	_, err := httpArcane{baseURL: srv.URL}.EnrollmentToken(context.Background(), "arc_key", worker1)
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Errorf("err = %v", err)
	}
}

func TestHTTPArcaneListsAgentsByNameWithTheirConnectedFlag(t *testing.T) {
	var gotKey string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.Header.Get("X-Api-Key")
		if r.URL.Path != "/api/agents" || r.URL.Query().Get("limit") != "100" {
			t.Errorf("request = %s", r.URL)
		}
		w.Write([]byte(`{"data":[{"name":"abc123","connected":null},{"name":"` + worker1 + `","connected":true},{"name":"` + worker2 + `","connected":false}],"success":true}`))
	}))
	defer srv.Close()
	got, err := httpArcane{baseURL: srv.URL}.ConnectedAgents(context.Background(), "arc_key")
	if err != nil {
		t.Fatal(err)
	}
	if gotKey != "arc_key" || !got[worker1] || got[worker2] || got["abc123"] {
		t.Errorf("key=%q got=%v", gotKey, got)
	}
}

func TestHTTPArcaneCountsAnAgentConnectedWhenAnyEntryWithItsNameIsConnected(t *testing.T) {
	for name, body := range map[string]string{
		"stale entry first": `[{"name":"` + worker1 + `","connected":false},{"name":"` + worker1 + `","connected":true}]`,
		"stale entry last":  `[{"name":"` + worker1 + `","connected":true},{"name":"` + worker1 + `","connected":null}]`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(`{"data":` + body + `,"success":true}`))
			}))
			defer srv.Close()
			got, err := httpArcane{baseURL: srv.URL}.ConnectedAgents(context.Background(), "arc_key")
			if err != nil {
				t.Fatal(err)
			}
			if !got[worker1] {
				t.Errorf("got = %v", got)
			}
		})
	}
}

func TestHTTPArcaneReportsTheSwarmNodesTheReconcileLeftWithoutAConnectedAgent(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":{"results":[` +
			`{"nodeId":"n1","state":"connected","environmentId":"0"},` +
			`{"nodeId":"n2","state":"none"},` +
			`{"nodeId":"n3","state":"ambiguous","candidates":[{"environmentId":"5"},{"environmentId":"6"}]}]},"success":true}`))
	}))
	defer srv.Close()
	got, err := httpArcane{baseURL: srv.URL}.ReconcileNodes(context.Background(), "arc_key")
	if err != nil {
		t.Fatal(err)
	}
	want := []UnboundNode{{ID: "n2", State: "none"}, {ID: "n3", State: "ambiguous"}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestHTTPArcaneBindsTheSwarmNodesToTheirAgentsWithAnEmptyBody(t *testing.T) {
	var gotKey, gotMethod, gotPath, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotMethod, gotPath = r.Header.Get("X-Api-Key"), r.Method, r.URL.Path
		buf := make([]byte, 50)
		n, _ := r.Body.Read(buf)
		gotBody = string(buf[:n])
		w.Write([]byte(`{"data":{"results":[]},"success":true}`))
	}))
	defer srv.Close()
	if _, err := (httpArcane{baseURL: srv.URL}).ReconcileNodes(context.Background(), "arc_key"); err != nil {
		t.Fatal(err)
	}
	if gotKey != "arc_key" || gotMethod != http.MethodPost || gotPath != "/api/agents/0/swarm/nodes/agents/reconcile" || gotBody != "{}" {
		t.Errorf("key=%q %s %s body=%q", gotKey, gotMethod, gotPath, gotBody)
	}
}

func TestHTTPArcaneListsTheIDsOfTheAgentEntriesNamedAfterANode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/agents" || r.URL.Query().Get("limit") != "100" || r.Header.Get("X-Api-Key") != "arc_key" {
			t.Errorf("request = %s key %q", r.URL, r.Header.Get("X-Api-Key"))
		}
		w.Write([]byte(`{"data":[{"id":"0","name":"Local Docker"},{"id":"7","name":"` + worker1 + `"},{"id":"8","name":"` + worker2 + `"},{"id":"9","name":"` + worker1 + `"}],"success":true}`))
	}))
	defer srv.Close()
	got, err := httpArcane{baseURL: srv.URL}.AgentIDs(context.Background(), "arc_key", worker1)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "7,9" {
		t.Errorf("ids = %v", got)
	}
}

func TestHTTPArcaneNeverListsTheLocalEnvironmentAsAnAgentEntry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"data":[{"id":"0","name":"` + worker1 + `"}],"success":true}`))
	}))
	defer srv.Close()
	got, err := httpArcane{baseURL: srv.URL}.AgentIDs(context.Background(), "arc_key", worker1)
	if err != nil || len(got) != 0 {
		t.Errorf("ids = %v err = %v", got, err)
	}
}

func TestHTTPArcaneDeletesAnAgentEntryByID(t *testing.T) {
	var gotKey, gotMethod, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey, gotMethod, gotPath = r.Header.Get("X-Api-Key"), r.Method, r.URL.Path
		w.Write([]byte(`{"success":true}`))
	}))
	defer srv.Close()
	if err := (httpArcane{baseURL: srv.URL}).DeleteAgent(context.Background(), "arc_key", "7"); err != nil {
		t.Fatal(err)
	}
	if gotKey != "arc_key" || gotMethod != http.MethodDelete || gotPath != "/api/agents/7" {
		t.Errorf("key=%q %s %s", gotKey, gotMethod, gotPath)
	}
}

func TestHTTPArcaneFailsWithTheStatusWhenAnAgentEntryCannotBeDeleted(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "no such agent", http.StatusNotFound)
	}))
	defer srv.Close()
	err := httpArcane{baseURL: srv.URL}.DeleteAgent(context.Background(), "arc_key", "7")
	if err == nil || !strings.Contains(err.Error(), "404") {
		t.Errorf("err = %v", err)
	}
}

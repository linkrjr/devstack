package swarm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

var statusLogin = ArcaneLogin{Username: "arcane", Password: "Saved-Pass.1234", APIKey: "arc_saved", EncryptionKey: strings.Repeat("a", 32)}

// arcaneStatus runs Status on a cluster with Arcane whose agent list is listed
// (a nil list makes the agent call fail) and whose manager answers when up.
func arcaneStatus(t *testing.T, vms string, up bool, listed map[string]bool) (string, *fakeArcane) {
	t.Helper()
	c, api := arcaneCluster(t, vms, up, listed, record{Shape: Shape{1, 2}, Arcane: true})
	if err := c.saveArcane(statusLogin); err != nil {
		t.Fatal(err)
	}
	return statusOf(t, c), api
}

// arcaneCluster builds the cluster arcaneStatus reports on, recorded as rec and
// with no saved login.
func arcaneCluster(t *testing.T, vms string, up bool, listed map[string]bool, rec record) (*Cluster, *fakeArcane) {
	t.Helper()
	lima := &fake{out: map[string]string{
		"list --json": vms,
		nodeLs:        "devstack-swarm-manager-1 Ready\ndevstack-swarm-worker-1 Ready\ndevstack-swarm-worker-2 Ready\n",
	}}
	api := &fakeArcane{listed: listed}
	if listed == nil {
		api.listErr = errors.New("no answer")
	}
	c := newCluster(t, lima, &fake{})
	c.ArcanePath = c.ShapePath + ".arcane"
	c.Arcane = api
	c.Probe = func(context.Context, string) error {
		if up {
			return nil
		}
		return errors.New("connection refused")
	}
	c.ProxyURL = func() (string, error) { return "http://arcane.swarm.localhost:8080", nil }
	if err := c.recordCluster(rec); err != nil {
		t.Fatal(err)
	}
	return c, api
}

func statusOf(t *testing.T, c *Cluster) string {
	t.Helper()
	var out strings.Builder
	if err := c.Status(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

// arcaneCell returns what the ARCANE column of node's row holds.
func arcaneCell(t *testing.T, out, node string) string {
	t.Helper()
	for _, l := range strings.Split(out, "\n") {
		if !strings.HasPrefix(l, node) {
			continue
		}
		for _, cell := range []string{"manager down", "manager", "agent connected", "agent down", "none"} {
			if strings.HasSuffix(strings.TrimSpace(l), "  "+cell) {
				return cell
			}
		}
		t.Fatalf("no ARCANE cell in row %q", l)
	}
	t.Fatalf("no row for %s in:\n%s", node, out)
	return ""
}

func threeVMs(worker2State string) string {
	return vmJSON(manager1, "Running", 2, 2) + vmJSON(worker1, "Running", 2, 2) + vmJSON(worker2, worker2State, 2, 2)
}

func TestStatusAddsAnArcaneColumnWhenTheClusterHasArcane(t *testing.T) {
	out, _ := arcaneStatus(t, threeVMs("Running"), true, map[string]bool{worker1: true, worker2: true})
	if !strings.Contains(strings.Split(out, "\n")[0], "ARCANE") {
		t.Errorf("no ARCANE column in:\n%s", out)
	}
}

func TestStatusShowsManagerWhenArcaneAnswers(t *testing.T) {
	out, _ := arcaneStatus(t, threeVMs("Running"), true, map[string]bool{worker1: true, worker2: true})
	if got := arcaneCell(t, out, manager1); got != "manager" {
		t.Errorf("manager-1 = %q", got)
	}
}

func TestStatusShowsManagerDownWhenArcaneDoesNotAnswer(t *testing.T) {
	out, _ := arcaneStatus(t, threeVMs("Running"), false, nil)
	if got := arcaneCell(t, out, manager1); got != "manager down" {
		t.Errorf("manager-1 = %q", got)
	}
}

func TestStatusStillShowsTheArcaneLinesWhenArcaneDoesNotAnswer(t *testing.T) {
	out, _ := arcaneStatus(t, threeVMs("Running"), false, nil)
	if !strings.Contains(out, "http://127.0.0.1:3552") || !strings.Contains(out, statusLogin.Password) {
		t.Errorf("no Arcane lines in:\n%s", out)
	}
}

func TestStatusShowsAgentConnectedForANodeWhoseAgentIsConnected(t *testing.T) {
	out, _ := arcaneStatus(t, threeVMs("Running"), true, map[string]bool{worker1: true, worker2: true})
	if got := arcaneCell(t, out, worker1); got != "agent connected" {
		t.Errorf("worker-1 = %q", got)
	}
}

func TestStatusShowsAgentDownForANodeWhoseAgentIsListedButNotConnected(t *testing.T) {
	out, _ := arcaneStatus(t, threeVMs("Running"), true, map[string]bool{worker1: true, worker2: false})
	if got := arcaneCell(t, out, worker2); got != "agent down" {
		t.Errorf("worker-2 = %q", got)
	}
}

func TestStatusShowsNoneForARunningNodeWithNoAgentInArcane(t *testing.T) {
	out, _ := arcaneStatus(t, threeVMs("Running"), true, map[string]bool{worker1: true})
	if got := arcaneCell(t, out, worker2); got != "none" {
		t.Errorf("worker-2 = %q", got)
	}
}

func TestStatusShowsNoneForANodeWhoseVMIsMissing(t *testing.T) {
	vms := vmJSON(manager1, "Running", 2, 2) + vmJSON(worker1, "Running", 2, 2)
	out, _ := arcaneStatus(t, vms, true, map[string]bool{worker1: true, worker2: true})
	if got := arcaneCell(t, out, worker2); got != "none" {
		t.Errorf("worker-2 = %q", got)
	}
}

func TestStatusShowsAgentDownForAStoppedVMEvenWhenArcaneStillListsItConnected(t *testing.T) {
	out, _ := arcaneStatus(t, threeVMs("Stopped"), true, map[string]bool{worker1: true, worker2: true})
	if got := arcaneCell(t, out, worker2); got != "agent down" {
		t.Errorf("worker-2 = %q", got)
	}
}

func TestStatusShowsAgentDownForExistingNodesWhenArcaneDoesNotAnswer(t *testing.T) {
	out, api := arcaneStatus(t, threeVMs("Running"), false, nil)
	if got := arcaneCell(t, out, worker1); got != "agent down" {
		t.Errorf("worker-1 = %q", got)
	}
	if api.listCalls != 0 {
		t.Errorf("listed the agents of an Arcane that does not answer")
	}
}

func TestStatusShowsAgentDownForExistingNodesWhenTheAgentListFails(t *testing.T) {
	out, _ := arcaneStatus(t, threeVMs("Running"), true, nil)
	if got := arcaneCell(t, out, worker1); got != "agent down" {
		t.Errorf("worker-1 = %q", got)
	}
}

func TestStatusNotesThatTheAgentListIsUnavailableWhenItFails(t *testing.T) {
	out, _ := arcaneStatus(t, threeVMs("Running"), true, nil)
	if !strings.Contains(out, "Arcane agent list unavailable: no answer") {
		t.Errorf("no note in:\n%s", out)
	}
}

func TestStatusAddsNoNoteWhenTheAgentListIsRead(t *testing.T) {
	out, _ := arcaneStatus(t, threeVMs("Running"), true, map[string]bool{worker1: true, worker2: true})
	if strings.Contains(out, "unavailable") {
		t.Errorf("unexpected note in:\n%s", out)
	}
}

func TestStatusShowsAgentConnectedWhenAnyEntryOfTheNodeIsConnected(t *testing.T) {
	for name, order := range map[string]string{
		"live agent first":  `{"name":"` + worker1 + `","connected":true},{"name":"` + worker1 + `","connected":false}`,
		"live agent second": `{"name":"` + worker1 + `","connected":false},{"name":"` + worker1 + `","connected":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Write([]byte(`{"data":[` + order + `],"success":true}`))
			}))
			defer srv.Close()
			c, _ := arcaneCluster(t, threeVMs("Running"), true, nil, record{Shape: Shape{1, 2}, Arcane: true})
			c.Arcane = httpArcane{baseURL: srv.URL}
			if err := c.saveArcane(statusLogin); err != nil {
				t.Fatal(err)
			}
			if got := arcaneCell(t, statusOf(t, c), worker1); got != "agent connected" {
				t.Errorf("worker-1 = %q", got)
			}
		})
	}
}

func TestStatusAsksNoAgentListOfAClusterWithoutAgentNodes(t *testing.T) {
	c, api := arcaneCluster(t, vmJSON(manager1, "Running", 2, 2), true, map[string]bool{}, record{Shape: Shape{1, 0}, Arcane: true})
	if err := c.saveArcane(statusLogin); err != nil {
		t.Fatal(err)
	}
	statusOf(t, c)
	if api.listCalls != 0 {
		t.Errorf("list calls = %d", api.listCalls)
	}
}

func TestStatusShowsNoArcaneLinesWhenTheRecordSaysNoArcaneButALoginIsLeftBehind(t *testing.T) {
	c, _ := arcaneCluster(t, threeVMs("Running"), true, map[string]bool{}, record{Shape: Shape{1, 2}})
	c.Probe = func(context.Context, string) error { t.Error("probed Arcane"); return nil }
	if err := c.saveArcane(statusLogin); err != nil {
		t.Fatal(err)
	}
	out := statusOf(t, c)
	if strings.Contains(strings.ToLower(out), "arcane") || strings.Contains(out, statusLogin.Password) {
		t.Errorf("output mentions Arcane:\n%s", out)
	}
}

func TestStatusShowsTheArcaneColumnAndSaysTheLoginIsMissingWhenTheRecordSaysArcane(t *testing.T) {
	c, _ := arcaneCluster(t, threeVMs("Running"), true, map[string]bool{}, record{Shape: Shape{1, 2}, Arcane: true})
	out := statusOf(t, c)
	if got := arcaneCell(t, out, manager1); got != "manager" {
		t.Errorf("manager-1 = %q in:\n%s", got, out)
	}
	if !strings.Contains(out, "Arcane login file is missing: "+c.ArcanePath+"; agent states cannot be checked without it") {
		t.Errorf("no missing-login note in:\n%s", out)
	}
}

func TestStatusShowsTheArcaneLinesWhenNoRecordExistsButALoginIsSaved(t *testing.T) {
	lima := &fake{out: map[string]string{"list --json": threeVMs("Running"), nodeLs: "devstack-swarm-manager-1 Ready\n"}}
	c := newCluster(t, lima, &fake{})
	c.ArcanePath = c.ShapePath + ".arcane"
	c.Arcane = &fakeArcane{listed: map[string]bool{}}
	c.Probe = func(context.Context, string) error { return nil }
	if err := c.saveArcane(statusLogin); err != nil {
		t.Fatal(err)
	}
	if out := statusOf(t, c); !strings.Contains(out, statusLogin.Password) {
		t.Errorf("no Arcane lines in:\n%s", out)
	}
}

func TestStatusAsksArcaneForTheAgentsWithTheSavedAPIKey(t *testing.T) {
	_, api := arcaneStatus(t, threeVMs("Running"), true, map[string]bool{})
	if len(api.apiKeys) != 1 || api.apiKeys[0] != statusLogin.APIKey {
		t.Errorf("api keys = %v", api.apiKeys)
	}
}

func TestStatusPrintsTheProxyAndDirectURLsTheUsernameAndThePassword(t *testing.T) {
	out, _ := arcaneStatus(t, threeVMs("Running"), true, map[string]bool{worker1: true, worker2: true})
	for _, want := range []string{"http://arcane.swarm.localhost:8080", "http://127.0.0.1:3552", "arcane", statusLogin.Password} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestStatusOmitsTheProxyURLWhenItCannotBeWorkedOut(t *testing.T) {
	lima := &fake{out: map[string]string{"list --json": threeVMs("Running"), nodeLs: "devstack-swarm-manager-1 Ready\n"}}
	c := newCluster(t, lima, &fake{})
	c.ArcanePath = c.ShapePath + ".arcane"
	c.Arcane = &fakeArcane{listed: map[string]bool{}}
	c.Probe = func(context.Context, string) error { return nil }
	c.ProxyURL = func() (string, error) { return "", errors.New("bad config") }
	if err := c.saveArcane(statusLogin); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := c.Status(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "arcane.swarm.localhost") || !strings.Contains(out.String(), "http://127.0.0.1:3552") {
		t.Errorf("output:\n%s", out.String())
	}
}

func TestStatusShowsNoArcaneLinesOrColumnOnAClusterWithoutArcane(t *testing.T) {
	lima := &fake{out: map[string]string{"list --json": threeVMs("Running"), nodeLs: "devstack-swarm-manager-1 Ready\n"}}
	c := newCluster(t, lima, &fake{})
	c.ArcanePath = c.ShapePath + ".arcane"
	c.Probe = func(context.Context, string) error { t.Error("probed Arcane"); return nil }
	var out strings.Builder
	if err := c.Status(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(out.String()), "arcane") || strings.Contains(out.String(), "3552") {
		t.Errorf("output mentions Arcane:\n%s", out.String())
	}
}

func TestCreatePrintsTheProxyURLAndTheDirectURL(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	c.ProxyURL = func() (string, error) { return "http://arcane.swarm.localhost", nil }
	out, err := createWithArcane(t, c)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"http://arcane.swarm.localhost", "http://127.0.0.1:3552"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestCreatePrintsThePasswordExactlyOnce(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	out, err := createWithArcane(t, c)
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out, savedLogin(t, c).Password); n != 1 {
		t.Errorf("password printed %d times:\n%s", n, out)
	}
}

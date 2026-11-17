package swarm

import (
	"context"
	"errors"
	"strings"
	"testing"
)

var statusLogin = ArcaneLogin{Username: "arcane", Password: "Saved-Pass.1234", APIKey: "arc_saved", EncryptionKey: strings.Repeat("a", 32)}

// arcaneStatus runs Status on a cluster with Arcane whose agent list is listed
// (a nil list makes the agent call fail) and whose manager answers when up.
func arcaneStatus(t *testing.T, vms string, up bool, listed map[string]bool) (string, *fakeArcane) {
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
	if err := c.recordCluster(record{Shape: Shape{1, 2}, Arcane: true}); err != nil {
		t.Fatal(err)
	}
	if err := c.saveArcane(statusLogin); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := c.Status(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	return out.String(), api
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

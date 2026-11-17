package swarm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// finishedArcaneCluster is a cluster that `swarm create` built with Arcane,
// with the calls and tokens of that create forgotten so a test sees only the
// re-run.
func finishedArcaneCluster(t *testing.T) (*simLima, *Cluster) {
	t.Helper()
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	lima.calls = nil
	api := c.Arcane.(*fakeArcane)
	api.tokenFor, api.listsAtToken = nil, nil
	return lima, c
}

func rerun(c *Cluster) (string, error) {
	var out strings.Builder
	err := c.Create(context.Background(), defaults(), &out)
	return out.String(), err
}

func TestCreateRerunWithNoArcaneOnAClusterBuiltWithArcaneFailsNamingBothChoicesAndSuggestsDelete(t *testing.T) {
	_, c := finishedArcaneCluster(t)
	err := c.Create(context.Background(), noArcane(), &strings.Builder{})
	for _, want := range []string{"with Arcane", "without Arcane", "--no-arcane", "devstack swarm delete"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
}

func TestCreateRerunWithArcaneOnAClusterBuiltWithNoArcaneFailsNamingBothChoicesAndSuggestsDelete(t *testing.T) {
	c := createCluster(t, newSim(), &fake{})
	if err := c.Create(context.Background(), noArcane(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	err := rerunErr(c)
	for _, want := range []string{"without Arcane", "with Arcane", "devstack swarm delete"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
}

func rerunErr(c *Cluster) error {
	_, err := rerun(c)
	return err
}

func TestCreateRerunWithAChangedArcaneChoiceChangesNoVMAndTouchesNoContainer(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	_ = c.Create(context.Background(), noArcane(), &strings.Builder{})
	if lima.changed() || lima.called("shell "+manager1+" sudo docker") || len(c.Arcane.(*fakeArcane).tokenFor) != 0 {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateRerunWithNoRecordOnAnArcaneClusterKeepsTheSavedLoginAsProofOfArcane(t *testing.T) {
	_, c := finishedArcaneCluster(t)
	if err := os.Remove(c.ShapePath); err != nil {
		t.Fatal(err)
	}
	if _, err := rerun(c); err != nil {
		t.Errorf("err = %v", err)
	}
}

func TestCreateRerunWithNoArcaneAndNoRecordOnAnArcaneClusterFailsAndChangesNothing(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	if err := os.Remove(c.ShapePath); err != nil {
		t.Fatal(err)
	}
	err := c.Create(context.Background(), noArcane(), &strings.Builder{})
	for _, want := range []string{"with Arcane", "--no-arcane", "devstack swarm delete"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
	if lima.changed() {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateRerunWithAChangedArcaneChoiceStillReportsDifferentCountsFirst(t *testing.T) {
	_, c := finishedArcaneCluster(t)
	o := noArcane()
	o.Workers = 1
	err := c.Create(context.Background(), o, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "1 worker") {
		t.Errorf("err = %v", err)
	}
}

func TestCreateRerunWithAChangedArcaneChoiceCreatesNoVMWhenOneWasDeleted(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	lima.deleteVM(worker1)
	err := c.Create(context.Background(), noArcane(), &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "--no-arcane") {
		t.Errorf("err = %v", err)
	}
	if lima.called("create") || lima.called("start") || lima.called("shell "+manager1+" sudo docker swarm") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateRerunWithAChangedArcaneChoiceStillReportsAStoppedNodeFirst(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	lima.vms[worker1] = "Stopped"
	err := c.Create(context.Background(), noArcane(), &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "stopped nodes: "+worker1) || strings.Contains(err.Error(), "--no-arcane") {
		t.Errorf("err = %v", err)
	}
}

func TestCreateRerunOnAClusterWithEveryArcanePartDoesNothingAndExitsZero(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	api := c.Arcane.(*fakeArcane)
	out, err := rerun(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, call := range lima.calls {
		for _, change := range []string{" docker run", " docker pull", " docker start", " docker rm", " volume rm", " swarm "} {
			if strings.Contains(call, change) {
				t.Errorf("a healthy cluster saw %q", call)
			}
		}
	}
	if lima.called("create") || lima.called("start") || len(api.tokenFor) != 0 {
		t.Errorf("calls = %v tokens = %v", lima.calls, api.tokenFor)
	}
	if !strings.Contains(out, "already exists and is healthy") {
		t.Errorf("out = %s", out)
	}
}

func TestCreateRerunOnAHealthyArcaneClusterPrintsTheArcaneURLAndLogin(t *testing.T) {
	_, c := finishedArcaneCluster(t)
	out, err := rerun(c)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{ArcaneDirectURL, "username:   arcane", "password:   " + savedLogin(t, c).Password} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestCreateRerunOnAHealthyArcaneClusterPrintsThePasswordExactlyOnce(t *testing.T) {
	_, c := finishedArcaneCluster(t)
	out, err := rerun(c)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(out, savedLogin(t, c).Password); got != 1 {
		t.Errorf("the password appears %d times:\n%s", got, out)
	}
}

func TestCreateRerunAfterRepairingANodePrintsThePasswordExactlyOnce(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	lima.deleteVM(worker1)
	out, err := rerun(c)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(out, savedLogin(t, c).Password); got != 1 {
		t.Errorf("the password appears %d times:\n%s", got, out)
	}
}

func TestCreateRerunOnAHealthyArcaneClusterWaitsForEveryAgentAndBindsTheNodes(t *testing.T) {
	_, c := finishedArcaneCluster(t)
	api := c.Arcane.(*fakeArcane)
	api.listCalls, api.reconciled = 0, 0
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if api.listCalls == 0 || api.reconciled == 0 {
		t.Errorf("list calls = %d, reconciled = %d", api.listCalls, api.reconciled)
	}
}

func TestCreateRerunOnAHealthyArcaneClusterAddsAMissingRouteOnTheRecordedContext(t *testing.T) {
	route := &fakeRoute{}
	docker := &fake{out: map[string]string{"context show": "orbstack"}}
	c := createCluster(t, newSim(), docker)
	c.AddRoute, c.RemoveRoute, c.HasRoute = route.add, route.remove, route.has
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	docker.out["context show"] = ContextName
	route.added, route.addedOn = 0, ""
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if route.added != 1 || route.addedOn != "orbstack" {
		t.Errorf("route added %d times on %q", route.added, route.addedOn)
	}
}

func TestCreateRerunAfterRepairingANodeAddsTheRoute(t *testing.T) {
	route := &fakeRoute{}
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	c.AddRoute, c.RemoveRoute, c.HasRoute = route.add, route.remove, route.has
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	lima.deleteVM(worker1)
	route.added = 0
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if route.added != 1 {
		t.Errorf("route added %d times", route.added)
	}
}

func TestCreateRerunStartsTheManagerContainerWhenItIsMissingWithTheSavedLogin(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	delete(lima.containers[manager1], arcaneName)
	login := savedLogin(t, c)
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	run := lima.runOn(manager1, arcaneImage)
	for _, want := range []string{"ARCANE_DEFAULT_ADMIN_PASSWORD=" + login.Password + "\n", "ARCANE_ADMIN_STATIC_API_KEY=" + login.APIKey + "\n", "ARCANE_ENCRYPTION_KEY=" + login.EncryptionKey + "\n"} {
		if run == "" || !strings.Contains(lima.stdins[run], want) {
			t.Errorf("stdin of %q lacks %q", run, want)
		}
	}
	if got := savedLogin(t, c); got != login {
		t.Errorf("saved login changed to %v", got)
	}
}

func TestCreateRerunKeepsTheHealthyAgentsWhenTheManagerContainerIsStartedOnItsSurvivingData(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	delete(lima.containers[manager1], arcaneName)
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if len(c.Arcane.(*fakeArcane).tokenFor) != 0 || lima.called("shell "+worker1+" sudo docker rm") || lima.called("shell "+worker2+" sudo docker volume rm") {
		t.Errorf("tokens = %v calls = %v", c.Arcane.(*fakeArcane).tokenFor, lima.calls)
	}
}

func TestCreateRerunReEnrollsEveryAgentWhenTheManagerContainerIsStartedOnAnEmptyDataVolume(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	delete(lima.containers[manager1], arcaneName)
	delete(lima.volumes[manager1], arcaneDataVol)
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Arcane.(*fakeArcane).tokenFor, ","); got != worker1+","+worker2 {
		t.Errorf("tokens for %q", got)
	}
	for _, n := range []string{worker1, worker2} {
		rm, vol := lima.index("shell "+n+" sudo docker rm -f "+arcaneAgentName), lima.index("shell "+n+" sudo docker volume rm -f "+arcaneAgentDataVol)
		run := lima.index("shell " + n + " sudo docker run")
		if rm < 0 || vol < rm || run < vol {
			t.Errorf("%s: rm=%d volume=%d run=%d calls=%v", n, rm, vol, run, lima.calls)
		}
	}
}

func TestCreateRerunSetsUpArcaneAgainWithTheSavedLoginWhenTheFirstManagerVMIsRecreated(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	o := defaults()
	o.Managers, o.Workers = 3, 1
	if err := c.Create(context.Background(), o, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	login := savedLogin(t, c)
	lima.deleteVM(manager1)
	lima.calls = nil
	c.Arcane.(*fakeArcane).tokenFor = nil
	if err := c.Create(context.Background(), o, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	run := lima.runOn(manager1, arcaneImage)
	if run == "" || !strings.Contains(lima.stdins[run], "ARCANE_DEFAULT_ADMIN_PASSWORD="+login.Password+"\n") {
		t.Errorf("stdin of %q:\n%s", run, lima.stdins[run])
	}
	if got := strings.Join(c.Arcane.(*fakeArcane).tokenFor, ","); got != "devstack-swarm-manager-2,devstack-swarm-manager-3,"+worker1 {
		t.Errorf("tokens for %q", got)
	}
}

func TestCreateRerunEnrollsAnAgentOnlyOnTheNodeWhoseVMWasRecreated(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	lima.deleteVM(worker1)
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Arcane.(*fakeArcane).tokenFor, ","); got != worker1 {
		t.Errorf("tokens for %q", got)
	}
	if lima.called("shell " + manager1 + " sudo docker run") {
		t.Errorf("the manager container was started again: %v", lima.calls)
	}
}

func TestCreateRerunBindsTheNodesAgainAfterEnrollingTheRecreatedNodesAgent(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	api := c.Arcane.(*fakeArcane)
	lima.deleteVM(worker1)
	api.listCalls, api.reconciled = 0, 0
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if api.reconciled == 0 {
		t.Error("the nodes were not bound again")
	}
}

func TestCreateRerunStartsAStoppedAgentContainerWithoutEnrollingItAgain(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	lima.containers[worker2][arcaneAgentName] = "exited"
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if !lima.called("shell " + worker2 + " sudo docker start " + arcaneAgentName) {
		t.Errorf("calls = %v", lima.calls)
	}
	if len(c.Arcane.(*fakeArcane).tokenFor) != 0 || lima.called("shell "+worker2+" sudo docker run") {
		t.Errorf("tokens = %v calls = %v", c.Arcane.(*fakeArcane).tokenFor, lima.calls)
	}
}

func TestCreateRerunEnrollsARunningAgentAgainWhenItStaysListedWithoutConnecting(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	api := c.Arcane.(*fakeArcane)
	api.stuck = map[string]bool{worker2: true}
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	if err := c.Create(context.Background(), o, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(api.tokenFor, ","); got != worker2 {
		t.Errorf("tokens for %q", got)
	}
	rm, vol := lima.index("shell "+worker2+" sudo docker rm -f "+arcaneAgentName), lima.index("shell "+worker2+" sudo docker volume rm -f "+arcaneAgentDataVol)
	run := lima.index("shell " + worker2 + " sudo docker run")
	if rm < 0 || vol < rm || run < vol {
		t.Errorf("rm=%d volume=%d run=%d calls=%v", rm, vol, run, lima.calls)
	}
}

func TestCreateRerunGivesEveryRunningAgentOneSharedGracePeriodBeforeEnrollingAnyAgain(t *testing.T) {
	_, c := finishedArcaneCluster(t)
	api := c.Arcane.(*fakeArcane)
	api.stuck = map[string]bool{worker1: true, worker2: true}
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	if err := c.Create(context.Background(), o, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if len(api.listsAtToken) != 2 || api.listsAtToken[0] != api.listsAtToken[1] {
		t.Errorf("list calls at each token = %v", api.listsAtToken)
	}
}

func TestCreateRerunEnrollsOnlyTheStuckAgentsAfterTheSharedGracePeriod(t *testing.T) {
	_, c := finishedArcaneCluster(t)
	api := c.Arcane.(*fakeArcane)
	api.stuck = map[string]bool{worker2: true}
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	if err := c.Create(context.Background(), o, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(api.tokenFor, ","); got != worker2 {
		t.Errorf("tokens for %q", got)
	}
}

func TestCreateRerunEnrollsARestartingAgentAgainWhenItNeverConnects(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	api := c.Arcane.(*fakeArcane)
	lima.containers[worker2][arcaneAgentName] = "restarting"
	api.stuck = map[string]bool{worker2: true}
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	if err := c.Create(context.Background(), o, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(api.tokenFor, ","); got != worker2 {
		t.Errorf("tokens for %q", got)
	}
	if lima.called("shell " + worker2 + " sudo docker start") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateRerunEnrollsAStartedAgentAgainWhenItStillDoesNotConnect(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	api := c.Arcane.(*fakeArcane)
	lima.containers[worker2][arcaneAgentName] = "exited"
	api.stuck = map[string]bool{worker2: true}
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	if err := c.Create(context.Background(), o, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(api.tokenFor, ","); got != worker2 {
		t.Errorf("tokens for %q", got)
	}
	start, rm := lima.index("shell "+worker2+" sudo docker start"), lima.index("shell "+worker2+" sudo docker rm -f "+arcaneAgentName)
	if start < 0 || rm < start {
		t.Errorf("start=%d rm=%d calls=%v", start, rm, lima.calls)
	}
}

func TestCreateRerunEnrollsAPausedAgentAgainInsteadOfStartingIt(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	lima.containers[worker2][arcaneAgentName] = "paused"
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Arcane.(*fakeArcane).tokenFor, ","); got != worker2 {
		t.Errorf("tokens for %q", got)
	}
	if lima.called("shell " + worker2 + " sudo docker start") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateRerunDoesNotEnrollARunningAgentAgainWhileItIsConnected(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if len(c.Arcane.(*fakeArcane).tokenFor) != 0 || lima.called("shell "+worker1+" sudo docker rm") {
		t.Errorf("tokens = %v calls = %v", c.Arcane.(*fakeArcane).tokenFor, lima.calls)
	}
}

func TestCreateRerunStartsAStoppedManagerContainerWithoutStartingANewOne(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	lima.containers[manager1][arcaneName] = "exited"
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if !lima.called("shell "+manager1+" sudo docker start "+arcaneName) || lima.called("shell "+manager1+" sudo docker run") {
		t.Errorf("calls = %v", lima.calls)
	}
	if len(c.Arcane.(*fakeArcane).tokenFor) != 0 {
		t.Errorf("agents enrolled again: %v", c.Arcane.(*fakeArcane).tokenFor)
	}
}

func TestCreateRerunFailsNamingTheNodeWhenARepairedAgentNeverConnects(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	lima.deleteVM(worker1)
	c.Arcane.(*fakeArcane).hold = map[string]bool{worker1: true}
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	err := c.Create(context.Background(), o, &strings.Builder{})
	for _, want := range []string{worker1, "connect", "devstack swarm create"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
}

func TestCreateRerunFinishesAnArcaneSetupThatFailedOnTheFirstRun(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	lima.failOn = "shell " + worker1 + " sudo docker pull"
	if _, err := createWithArcane(t, c); err == nil {
		t.Fatal("the first create did not fail")
	}
	lima.failOn = ""
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if got := lima.containers[worker1][arcaneAgentName]; got != "running" {
		t.Errorf("agent on %s is %q", worker1, got)
	}
	if got := lima.containers[manager1][arcaneName]; got != "running" {
		t.Errorf("Arcane on %s is %q", manager1, got)
	}
}

func TestCreateRerunFailsNamingTheLoginFileAndChangesNothingWhenTheSavedLoginIsGoneButArcaneRuns(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	if err := os.Remove(c.ArcanePath); err != nil {
		t.Fatal(err)
	}
	_, err := rerun(c)
	for _, want := range []string{"arcane.json", "devstack swarm delete"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
	if err != nil && strings.Contains(err.Error(), "devstack swarm create") {
		t.Errorf("err %v sends the user back to a create that cannot finish", err)
	}
	if _, statErr := os.Stat(c.ArcanePath); statErr == nil {
		t.Error("a new login was saved")
	}
	for _, change := range []string{" docker rm", " docker volume rm", " docker run", " docker start"} {
		for _, call := range lima.calls {
			if strings.Contains(call, change) {
				t.Errorf("the failed re-run ran %q", call)
			}
		}
	}
}

func TestCreateRerunFailsWhenTheSavedLoginIsGoneAndOnlyTheManagerDataVolumeRemains(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	delete(lima.containers[manager1], arcaneName)
	if err := os.Remove(c.ArcanePath); err != nil {
		t.Fatal(err)
	}
	_, err := rerun(c)
	if err == nil || !strings.Contains(err.Error(), "arcane.json") {
		t.Errorf("err = %v", err)
	}
	if lima.called("shell " + manager1 + " sudo docker run") {
		t.Errorf("Arcane was started: %v", lima.calls)
	}
}

func TestCreateRerunSavesANewLoginAndStartsArcaneWhenTheSavedLoginIsGoneAndManagerHasNeitherContainerNorData(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	old := savedLogin(t, c)
	delete(lima.containers[manager1], arcaneName)
	delete(lima.volumes[manager1], arcaneDataVol)
	if err := os.Remove(c.ArcanePath); err != nil {
		t.Fatal(err)
	}
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	got := savedLogin(t, c)
	if got.Password == old.Password {
		t.Error("the saved login was not renewed")
	}
	run := lima.runOn(manager1, arcaneImage)
	if run == "" || !strings.Contains(lima.stdins[run], "ARCANE_DEFAULT_ADMIN_PASSWORD="+got.Password+"\n") {
		t.Errorf("stdin of %q lacks the new password", run)
	}
	if got := strings.Join(c.Arcane.(*fakeArcane).tokenFor, ","); got != worker1+","+worker2 {
		t.Errorf("tokens for %q", got)
	}
}

func TestCreateRerunFailsNamingTheManagerNodeWhenArcaneNeverAnswers(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	delete(lima.containers[manager1], arcaneName)
	c.Probe = func(context.Context, string) error { return errors.New("refused") }
	o := defaults()
	o.Timeout = 30 * time.Millisecond
	err := c.Create(context.Background(), o, &strings.Builder{})
	for _, want := range []string{manager1, "wait for Arcane to answer", "devstack swarm create"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
}

func TestCreateRerunOnAClusterWithNoArcaneRunsNoArcaneStep(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	if err := c.Create(context.Background(), noArcane(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	lima.calls = nil
	if err := c.Create(context.Background(), noArcane(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	api := c.Arcane.(*fakeArcane)
	if lima.called("shell "+manager1+" sudo docker ps") || len(api.tokenFor) != 0 || api.listCalls != 0 || api.reconciled != 0 {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestHTTPArcaneCountsAnAgentConnectedWhenAnotherAgentOfTheSameNameIsNot(t *testing.T) {
	for name, body := range map[string]string{
		"stale entry last":  `[{"name":"` + worker1 + `","connected":true},{"name":"` + worker1 + `","connected":false}]`,
		"stale entry first": `[{"name":"` + worker1 + `","connected":false},{"name":"` + worker1 + `","connected":true}]`,
		"stale entry null":  `[{"name":"` + worker1 + `","connected":true},{"name":"` + worker1 + `","connected":null}]`,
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
				t.Errorf("got %v", got)
			}
		})
	}
}

func TestCreateRerunDeletesEveryStaleAgentEntryOfANodeWhoseAgentContainerIsGone(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	api := c.Arcane.(*fakeArcane)
	api.entries = map[string][]string{worker1: {"7", "9"}, worker2: {"8"}}
	delete(lima.containers[worker1], arcaneAgentName)
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(api.deleted, ","); got != "7,9" {
		t.Errorf("deleted entries %q", got)
	}
}

func TestCreateRerunDeletesTheStaleAgentEntriesBeforeEnrollingTheNodesAgentAgain(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	c.Arcane.(*fakeArcane).entries = map[string][]string{worker1: {"7"}}
	delete(lima.containers[worker1], arcaneAgentName)
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	del, run := lima.index("arcane delete 7"), lima.index("shell "+worker1+" sudo docker run")
	if del < 0 || run < del {
		t.Errorf("delete=%d run=%d calls=%v", del, run, lima.calls)
	}
}

func TestCreateRerunKeepsTheAgentEntriesOfNodesWhoseAgentIsHealthy(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	api := c.Arcane.(*fakeArcane)
	api.entries = map[string][]string{worker1: {"7"}, worker2: {"8"}}
	delete(lima.containers[worker1], arcaneAgentName)
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if lima.called("arcane list " + worker2) {
		t.Errorf("looked up the healthy node's entries: %v", lima.calls)
	}
}

func TestCreateRerunFailsNamingTheNodeBeforeRemovingAnythingWhenTheAgentEntriesCannotBeListed(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	api := c.Arcane.(*fakeArcane)
	api.idsErr = errors.New("Arcane answered 500")
	delete(lima.containers[worker1], arcaneAgentName)
	err := rerunErr(c)
	for _, want := range []string{worker1, "list the Arcane agent entries", "Arcane answered 500"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
	if len(api.deleted) != 0 || len(api.tokenFor) != 0 || lima.called("shell "+worker1+" sudo docker rm") || lima.called("shell "+worker1+" sudo docker volume rm") || lima.called("shell "+worker1+" sudo docker run") {
		t.Errorf("deleted = %v tokens = %v calls = %v", api.deleted, api.tokenFor, lima.calls)
	}
}

func TestCreateRerunFailsNamingTheNodeBeforeRemovingTheAgentContainerWhenAnEntryCannotBeDeleted(t *testing.T) {
	lima, c := finishedArcaneCluster(t)
	api := c.Arcane.(*fakeArcane)
	api.entries = map[string][]string{worker1: {"7"}}
	api.deleteErr = errors.New("Arcane answered 500")
	delete(lima.containers[worker1], arcaneAgentName)
	err := rerunErr(c)
	for _, want := range []string{worker1, "delete the old Arcane agent entry", "Arcane answered 500"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v lacks %q", err, want)
		}
	}
	if len(api.tokenFor) != 0 || lima.called("shell "+worker1+" sudo docker rm") || lima.called("shell "+worker1+" sudo docker run") {
		t.Errorf("tokens = %v calls = %v", api.tokenFor, lima.calls)
	}
}

func TestCreateRerunPrintsNothingAboutTheRouteWhenItAlreadyExists(t *testing.T) {
	route := &fakeRoute{}
	c := routedCluster(t, route)
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	route.left = true
	out, err := rerun(c)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "added route") {
		t.Errorf("output:\n%s", out)
	}
}

func TestCreateRerunStillAsksTheProxyForTheRouteWhenItAlreadyExists(t *testing.T) {
	route := &fakeRoute{}
	c := routedCluster(t, route)
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	route.left, route.added = true, 0
	if _, err := rerun(c); err != nil {
		t.Fatal(err)
	}
	if route.added != 1 {
		t.Errorf("route added %d times", route.added)
	}
}

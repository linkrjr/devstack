package swarm

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
)

// fakeRoute stands in for the devstack proxy's Arcane route.
type fakeRoute struct {
	added, removed int
	port           int
	// addedOn, removedOn and probedOn are the docker context each call was told to use.
	addedOn, removedOn, probedOn string
	probes                       int
	addErr                       error
	removeErr                    error
	// left is whether a route container is left on the proxy, found by has.
	left bool
	// onRemove, when set, runs as the route is removed.
	onRemove func()
}

func (f *fakeRoute) has(_ context.Context, dockerContext string) bool {
	f.probes++
	f.probedOn = dockerContext
	return f.left
}

func (f *fakeRoute) add(_ context.Context, port int, dockerContext string) (string, error) {
	f.added++
	f.port = port
	f.addedOn = dockerContext
	return "http://arcane.swarm.localhost", f.addErr
}

func (f *fakeRoute) remove(_ context.Context, dockerContext string) error {
	f.removed++
	f.removedOn = dockerContext
	if f.onRemove != nil {
		f.onRemove()
	}
	return f.removeErr
}

func routedCluster(t *testing.T, route *fakeRoute) *Cluster {
	t.Helper()
	c := createCluster(t, newSim(), &fake{})
	c.AddRoute, c.RemoveRoute, c.HasRoute = route.add, route.remove, route.has
	return c
}

func TestCreateAddsTheArcaneRouteAndPrintsItsURL(t *testing.T) {
	route := &fakeRoute{}
	out, err := createWithArcane(t, routedCluster(t, route))
	if err != nil {
		t.Fatal(err)
	}
	if route.added != 1 || !strings.Contains(out, "http://arcane.swarm.localhost") {
		t.Errorf("added = %d, output:\n%s", route.added, out)
	}
}

func TestCreateRoutesTheMacPortArcaneAnswersOn(t *testing.T) {
	route := &fakeRoute{}
	if _, err := createWithArcane(t, routedCluster(t, route)); err != nil {
		t.Fatal(err)
	}
	if route.port != 3552 {
		t.Errorf("port = %d", route.port)
	}
}

func TestCreateWithoutArcaneAddsNoRoute(t *testing.T) {
	route := &fakeRoute{}
	var out strings.Builder
	if err := routedCluster(t, route).Create(context.Background(), noArcane(), &out); err != nil {
		t.Fatal(err)
	}
	if route.added != 0 {
		t.Errorf("added = %d", route.added)
	}
}

func TestCreateWarnsNamingTheDirectURLAndSucceedsWhenTheRouteCannotBeAdded(t *testing.T) {
	route := &fakeRoute{addErr: errors.New("docker is not running: start Docker Desktop, OrbStack or Colima")}
	out, err := createWithArcane(t, routedCluster(t, route))
	if err != nil {
		t.Fatalf("create failed: %v", err)
	}
	if !strings.Contains(out, "devstack: warning:") || !strings.Contains(out, "http://127.0.0.1:3552") || !strings.Contains(out, "docker is not running") {
		t.Errorf("output:\n%s", out)
	}
}

func TestCreateAddsNoRouteWhenArcaneFailsToStart(t *testing.T) {
	route := &fakeRoute{}
	lima := newSim()
	lima.failOn = "shell " + manager1 + " sudo docker pull"
	c := createCluster(t, lima, &fake{})
	c.AddRoute, c.RemoveRoute = route.add, route.remove
	if _, err := createWithArcane(t, c); err == nil {
		t.Fatal("want an error")
	}
	if route.added != 0 {
		t.Errorf("added = %d", route.added)
	}
}

func TestDeleteRemovesTheArcaneRoute(t *testing.T) {
	route := &fakeRoute{}
	c := routedCluster(t, route)
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if route.removed != 1 {
		t.Errorf("removed = %d", route.removed)
	}
}

func TestDeleteLeavesTheRouteAloneOnAClusterWithoutArcane(t *testing.T) {
	route := &fakeRoute{}
	c := routedCluster(t, route)
	if err := c.Create(context.Background(), noArcane(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if route.removed != 0 {
		t.Errorf("removed = %d", route.removed)
	}
}

func TestDeleteWarnsAndExitsCleanlyWhenTheRouteCannotBeRemoved(t *testing.T) {
	route := &fakeRoute{removeErr: errors.New("docker is not running")}
	c := routedCluster(t, route)
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := c.Delete(context.Background(), &out); err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if !strings.Contains(out.String(), "devstack: warning:") || !strings.Contains(out.String(), "docker is not running") {
		t.Errorf("output:\n%s", out.String())
	}
}

func TestDeleteRemovesTheRouteAfterSwitchingOffTheSwarmContext(t *testing.T) {
	route := &fakeRoute{}
	docker := &fake{out: map[string]string{"context ls --quiet": ContextName + "\n", "context show": ContextName + "\n"}}
	c := createCluster(t, newSim(), docker)
	c.AddRoute, c.RemoveRoute, c.HasRoute = route.add, route.remove, route.has
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	docker.calls = nil
	switched := false
	route.onRemove = func() { switched = docker.called("context use default") }
	if err := c.Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if route.removed != 1 || !switched {
		t.Errorf("removed = %d, switched to the default context first = %v", route.removed, switched)
	}
}

func TestDeleteRemovesALeftoverRouteWhenNoRecordOrLoginIsLeft(t *testing.T) {
	route := &fakeRoute{left: true}
	c := routedCluster(t, route)
	var out strings.Builder
	if err := c.Delete(context.Background(), &out); err != nil {
		t.Fatal(err)
	}
	if route.removed != 1 {
		t.Errorf("removed = %d, output:\n%s", route.removed, out.String())
	}
}

func TestDeleteRemovesTheRouteOfAClusterWhoseCreateFailedBeforeItWasRecorded(t *testing.T) {
	route := &fakeRoute{}
	c := routedCluster(t, route)
	if err := os.WriteFile(c.ArcanePath, []byte(`{"username":"arcane"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if route.removed != 1 {
		t.Errorf("removed = %d", route.removed)
	}
}

// swarmCurrent is a docker whose current context is the swarm's, as after
// `docker context use devstack-swarm`.
func swarmCurrent() *fake {
	return &fake{out: map[string]string{"context ls --quiet": ContextName + "\n", "context show": ContextName + "\n"}}
}

func TestCreateRoutesOnTheCurrentLocalContextAndRecordsIt(t *testing.T) {
	route := &fakeRoute{}
	docker := &fake{out: map[string]string{"context show": "orbstack\n"}}
	c := createCluster(t, newSim(), docker)
	c.AddRoute, c.RemoveRoute, c.HasRoute = route.add, route.remove, route.has
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	r, _, _ := c.loadRecord()
	if route.addedOn != "orbstack" || r.LocalContext != "orbstack" {
		t.Errorf("route added on %q, recorded %q, want orbstack", route.addedOn, r.LocalContext)
	}
}

func TestCreateRecordsNoLocalContextWhenTheRouteCannotBeAdded(t *testing.T) {
	route := &fakeRoute{addErr: errors.New("docker is not running")}
	docker := &fake{out: map[string]string{"context show": "orbstack\n"}}
	c := createCluster(t, newSim(), docker)
	c.AddRoute, c.RemoveRoute, c.HasRoute = route.add, route.remove, route.has
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	if r, _, _ := c.loadRecord(); r.LocalContext != "" {
		t.Errorf("recorded %q", r.LocalContext)
	}
}

func TestDeleteRemovesTheRouteOnTheRecordedContextWhileTheSwarmContextIsCurrent(t *testing.T) {
	route := &fakeRoute{}
	docker := &fake{out: map[string]string{"context show": "orbstack\n"}}
	c := createCluster(t, newSim(), docker)
	c.AddRoute, c.RemoveRoute, c.HasRoute = route.add, route.remove, route.has
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	docker.out = swarmCurrent().out
	docker.calls = nil
	if err := c.Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if route.removedOn != "orbstack" {
		t.Errorf("route removed on %q, want orbstack", route.removedOn)
	}
}

func TestDeleteSwitchesBackToTheRecordedContextRatherThanDefault(t *testing.T) {
	route := &fakeRoute{}
	docker := &fake{out: map[string]string{"context show": "orbstack\n"}}
	c := createCluster(t, newSim(), docker)
	c.AddRoute, c.RemoveRoute, c.HasRoute = route.add, route.remove, route.has
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	docker.out = swarmCurrent().out
	docker.calls = nil
	if err := c.Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if !docker.called("context use orbstack") || docker.called("context use default") {
		t.Errorf("docker calls: %v", docker.calls)
	}
}

func TestDeleteFallsBackToDefaultWhenTheRecordedContextCannotBeUsed(t *testing.T) {
	route := &fakeRoute{}
	docker := &fake{out: map[string]string{"context show": "orbstack\n"}, err: map[string]error{"context use orbstack": errors.New("not found")}}
	c := createCluster(t, newSim(), docker)
	c.AddRoute, c.RemoveRoute, c.HasRoute = route.add, route.remove, route.has
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	docker.out = swarmCurrent().out
	docker.calls = nil
	if err := c.Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if !docker.called("context use default") || !docker.called("context rm --force "+ContextName) {
		t.Errorf("docker calls: %v", docker.calls)
	}
}

func TestDeleteLeavesTheLocalContextUnknownWhenTheSwarmContextWasCurrentAtCreate(t *testing.T) {
	route := &fakeRoute{}
	c := createCluster(t, newSim(), swarmCurrent())
	c.AddRoute, c.RemoveRoute, c.HasRoute = route.add, route.remove, route.has
	if _, err := createWithArcane(t, c); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if route.addedOn != "" || route.removedOn != "" {
		t.Errorf("route added on %q, removed on %q, want neither pinned", route.addedOn, route.removedOn)
	}
}

func TestDeleteDoesNotLookForALeftoverRouteOnAClusterWithoutArcane(t *testing.T) {
	route := &fakeRoute{}
	c := routedCluster(t, route)
	if err := c.Create(context.Background(), noArcane(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(context.Background(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if route.probes != 0 {
		t.Errorf("probes = %d", route.probes)
	}
}

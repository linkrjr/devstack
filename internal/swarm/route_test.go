package swarm

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// fakeRoute stands in for the devstack proxy's Arcane route.
type fakeRoute struct {
	added, removed int
	port           int
	addErr         error
	removeErr      error
}

func (f *fakeRoute) add(_ context.Context, port int) (string, error) {
	f.added++
	f.port = port
	return "http://arcane.swarm.localhost", f.addErr
}

func (f *fakeRoute) remove(context.Context) error {
	f.removed++
	return f.removeErr
}

func routedCluster(t *testing.T, route *fakeRoute) *Cluster {
	t.Helper()
	c := createCluster(t, newSim(), &fake{})
	c.AddRoute, c.RemoveRoute = route.add, route.remove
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

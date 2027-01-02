package stack

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

// routeRunner records every docker call and answers `docker ps` with ps.
func routeRunner(calls *[][]string, ps string) runner {
	return func(_ context.Context, _ string, _ io.Reader, stdout, _ io.Writer, args ...string) error {
		*calls = append(*calls, args)
		switch {
		case args[0] == "ps":
			_, _ = io.WriteString(stdout, ps)
		case args[0] == "inspect" && slices.Contains(args, "{{json .NetworkSettings.Networks}}"):
			_, _ = io.WriteString(stdout, "{}")
		}
		return nil
	}
}

func composeUp(calls [][]string, project string) bool {
	return slices.ContainsFunc(calls, func(c []string) bool {
		return slices.Equal(c[:3], []string{"compose", "-p", project}) && slices.Contains(c, "up")
	})
}

func composeDown(calls [][]string, project string) bool {
	return slices.ContainsFunc(calls, func(c []string) bool {
		return slices.Equal(c[:3], []string{"compose", "-p", project}) && slices.Contains(c, "down")
	})
}

const arcaneRoutePS = "devstack-swarm-arcane\tarcane.swarm.localhost\n"

func TestArcaneRouteDefinitionServesTheArcaneHostnameFromTheHostPort(t *testing.T) {
	data, err := arcaneRouteDefinition(3552)
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Name     string
		Services map[string]struct {
			Labels  map[string]string
			Restart string
		}
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	svc := f.Services["route"]
	want := map[string]string{
		"devstack.service": "arcane-route",
		"devstack.hosts":   "arcane.swarm.localhost",
		"traefik.enable":   "true",
		"traefik.http.routers.devstack-arcane.rule":                     "Host(`arcane.swarm.localhost`)",
		"traefik.http.routers.devstack-arcane.entrypoints":              "web",
		"traefik.http.routers.devstack-arcane.service":                  "devstack-arcane",
		"traefik.http.services.devstack-arcane.loadbalancer.server.url": "http://host.docker.internal:3552",
	}
	for k, v := range want {
		if svc.Labels[k] != v {
			t.Errorf("label %s = %q, want %q", k, svc.Labels[k], v)
		}
	}
	if f.Name != "devstack-swarm-arcane" || svc.Restart != "unless-stopped" {
		t.Errorf("name = %q, restart = %q", f.Name, svc.Restart)
	}
}

func TestArcaneProxyURLLeavesOutPort80(t *testing.T) {
	if got := ArcaneProxyURL(80); got != "http://arcane.swarm.localhost" {
		t.Errorf("url = %q", got)
	}
	if got := ArcaneProxyURL(8080); got != "http://arcane.swarm.localhost:8080" {
		t.Errorf("url = %q", got)
	}
}

func TestAddArcaneRouteStartsTheRouteThenTheProxy(t *testing.T) {
	// Not the machine's real port 80, which may be a running devstack proxy.
	old := portInUse
	portInUse = busy()
	t.Cleanup(func() { portInUse = old })
	var calls [][]string
	s := Stack{run: routeRunner(&calls, arcaneRoutePS)}
	if err := s.addArcaneRoute(context.Background(), 80, 3552); err != nil {
		t.Fatal(err)
	}
	route := slices.IndexFunc(calls, func(c []string) bool { return slices.Contains(c, "devstack-swarm-arcane") && slices.Contains(c, "up") })
	proxy := slices.IndexFunc(calls, func(c []string) bool { return slices.Contains(c, "devstack-shared") && slices.Contains(c, "up") })
	if route < 0 || proxy < 0 || route > proxy {
		t.Errorf("calls = %v, want the route started before the proxy", calls)
	}
}

func TestAddArcaneRouteFailsNamingTheBusyProxyPort(t *testing.T) {
	old := portInUse
	portInUse = busy(8080)
	t.Cleanup(func() { portInUse = old })
	var calls [][]string
	s := Stack{run: routeRunner(&calls, arcaneRoutePS)}
	err := s.addArcaneRoute(context.Background(), 8080, 3552)
	if err == nil || !strings.Contains(err.Error(), "8080") {
		t.Errorf("err = %v, want the busy port named", err)
	}
	if composeUp(calls, "devstack-swarm-arcane") {
		t.Errorf("route started although the proxy cannot take its port: %v", calls)
	}
}

func TestOtherProjectsDownKeepsTheProxyWhileTheArcaneRouteExists(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "shop", run: routeRunner(&calls, arcaneRoutePS)}
	if err := s.SyncShared(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	if composeDown(calls, "devstack-shared") || !composeUp(calls, "devstack-shared") {
		t.Errorf("calls = %v, want the proxy kept", calls)
	}
}

func TestRemoveArcaneRouteDetachesThenRemovesTheRouteAndTheProxyWhenNothingElseNeedsIt(t *testing.T) {
	var calls [][]string
	s := Stack{run: routeRunner(&calls, "")}
	if err := s.removeArcaneRoute(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	detach := slices.IndexFunc(calls, func(c []string) bool {
		return slices.Equal(c, []string{"network", "disconnect", "--force", "devstack-swarm-arcane_default", "devstack-proxy"})
	})
	down := slices.IndexFunc(calls, func(c []string) bool {
		return slices.Equal(c, []string{"compose", "-p", "devstack-swarm-arcane", "down"})
	})
	if detach < 0 || down < 0 || detach > down {
		t.Errorf("calls = %v, want the proxy detached before the route is removed", calls)
	}
	if !composeDown(calls, "devstack-shared") {
		t.Errorf("calls = %v, want the proxy removed", calls)
	}
}

func TestRemoveArcaneRouteKeepsTheProxyForAProjectThatStillNeedsIt(t *testing.T) {
	var calls [][]string
	s := Stack{run: routeRunner(&calls, "shop\tmailpit.shop.localhost\n")}
	if err := s.removeArcaneRoute(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	if composeDown(calls, "devstack-shared") {
		t.Errorf("calls = %v, want the proxy kept", calls)
	}
}

func TestDownInAnotherProjectKeepsTheProxyWhileTheArcaneRouteExists(t *testing.T) {
	var calls [][]string
	run := routeRunner(&calls, arcaneRoutePS)
	s := Stack{Name: "shop", run: func(ctx context.Context, dir string, stdin io.Reader, stdout, stderr io.Writer, args ...string) error {
		if args[len(args)-1] == "-aq" {
			_, _ = io.WriteString(stdout, "abc123\n")
			return nil
		}
		return run(ctx, dir, stdin, stdout, stderr, args...)
	}}
	if err := s.Down(context.Background(), false, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !composeDown(calls, "shop") {
		t.Fatalf("calls = %v, want the project taken down", calls)
	}
	if composeDown(calls, "devstack-shared") || !composeUp(calls, "devstack-shared") {
		t.Errorf("calls = %v, want the proxy kept", calls)
	}
}

func TestLocalDockerRefusesToGuessWhenTheSwarmContextIsCurrentAndNoContextIsGiven(t *testing.T) {
	var calls [][]string
	_, err := localDocker(context.Background(), contextRunner(&calls, "devstack-swarm\n"), "")
	if err == nil || !strings.Contains(err.Error(), "devstack-swarm") || !strings.Contains(err.Error(), "docker context use") {
		t.Errorf("err = %v, want the swarm context named and `docker context use` suggested", err)
	}
}

func TestLocalDockerPinsTheGivenContextWithoutReadingTheCurrentOne(t *testing.T) {
	var calls [][]string
	run, err := localDocker(context.Background(), contextRunner(&calls, "devstack-swarm\n"), "orbstack")
	if err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), "", nil, io.Discard, io.Discard, "info"); err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"--context", "orbstack", "info"}}; !slices.EqualFunc(calls, want, slices.Equal) {
		t.Errorf("calls = %v, want %v", calls, want)
	}
}

func TestLocalDockerPinsTheCurrentContextWhenItIsNotTheSwarmOne(t *testing.T) {
	var calls [][]string
	run, err := localDocker(context.Background(), contextRunner(&calls, "orbstack\n"), "")
	if err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), "", nil, io.Discard, io.Discard, "info"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"--context", "orbstack", "info"}; !slices.ContainsFunc(calls, func(c []string) bool { return slices.Equal(c, want) }) {
		t.Errorf("calls = %v, want %v", calls, want)
	}
}

func TestLocalDockerLeavesCallsAloneWhenTheCurrentContextCannotBeRead(t *testing.T) {
	var calls [][]string
	base := func(_ context.Context, _ string, _ io.Reader, _, _ io.Writer, args ...string) error {
		calls = append(calls, args)
		if args[0] == "context" {
			return errors.New("no docker")
		}
		return nil
	}
	run, err := localDocker(context.Background(), base, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := run(context.Background(), "", nil, io.Discard, io.Discard, "info"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"info"}; !slices.ContainsFunc(calls, func(c []string) bool { return slices.Equal(c, want) }) {
		t.Errorf("calls = %v, want %v", calls, want)
	}
}

// contextRunner answers `docker context show` with current and records every call.
func contextRunner(calls *[][]string, current string) runner {
	return func(_ context.Context, _ string, _ io.Reader, stdout, _ io.Writer, args ...string) error {
		*calls = append(*calls, args)
		if slices.Equal(args, []string{"context", "show"}) {
			_, _ = io.WriteString(stdout, current)
		}
		return nil
	}
}

func TestArcaneRouteExistsWhenTheRouteContainerIsListed(t *testing.T) {
	var calls [][]string
	run := func(_ context.Context, _ string, _ io.Reader, stdout, _ io.Writer, args ...string) error {
		calls = append(calls, args)
		_, _ = io.WriteString(stdout, "0123abc\n")
		return nil
	}
	if !(Stack{run: run}).arcaneRouteExists(context.Background()) {
		t.Errorf("want the route found, calls = %v", calls)
	}
	if want := []string{"ps", "-aq", "--filter", "name=^devstack-arcane-route$"}; !slices.ContainsFunc(calls, func(c []string) bool { return slices.Equal(c, want) }) {
		t.Errorf("calls = %v, want %v", calls, want)
	}
}

func TestArcaneRouteDoesNotExistWhenNoContainerIsListed(t *testing.T) {
	var calls [][]string
	if (Stack{run: routeRunner(&calls, "")}).arcaneRouteExists(context.Background()) {
		t.Error("want no route")
	}
}

func TestArcaneRouteDoesNotExistWhenDockerFails(t *testing.T) {
	run := func(context.Context, string, io.Reader, io.Writer, io.Writer, ...string) error {
		return errors.New("down")
	}
	if (Stack{run: run}).arcaneRouteExists(context.Background()) {
		t.Error("want no route")
	}
}

func TestLeftoverRouteErrorNamesTheContainerAndTheRetry(t *testing.T) {
	err := arcaneRouteLeftover(errors.New("docker is not running"))
	for _, want := range []string{"docker is not running", "devstack-arcane-route", "devstack-swarm-arcane", "devstack swarm delete"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want it to name %q", err, want)
		}
	}
}

func TestArcaneRouteLookupAsksDockerOnlyOnceOnTheGivenContext(t *testing.T) {
	var calls [][]string
	run := pinned(contextRunner(&calls, ""), "orbstack")
	(Stack{run: run}).arcaneRouteExists(context.Background())
	want := [][]string{{"--context", "orbstack", "ps", "-aq", "--filter", "name=^devstack-arcane-route$"}}
	if !slices.EqualFunc(calls, want, slices.Equal) {
		t.Errorf("calls = %v, want %v", calls, want)
	}
}

func TestLeftoverRouteErrorSaysHowToPointDockerAtTheMacsContext(t *testing.T) {
	if err := arcaneRouteLeftover(errors.New("x")); !strings.Contains(err.Error(), "docker context use") {
		t.Errorf("err = %v", err)
	}
}

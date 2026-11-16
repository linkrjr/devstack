package stack

import (
	"context"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"
)

// routeRunner records every docker call and the stdin of each, and answers
// `docker ps` with ps.
func routeRunner(calls *[][]string, stdins map[string]string, ps string) runner {
	return func(_ context.Context, _ string, stdin io.Reader, stdout, _ io.Writer, args ...string) error {
		*calls = append(*calls, args)
		if stdin != nil {
			data, _ := io.ReadAll(stdin)
			stdins[strings.Join(args, " ")] = string(data)
		}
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
	var calls [][]string
	stdins := map[string]string{}
	s := Stack{run: routeRunner(&calls, stdins, arcaneRoutePS)}
	if err := s.addArcaneRoute(context.Background(), 80, 3552); err != nil {
		t.Fatal(err)
	}
	route := slices.IndexFunc(calls, func(c []string) bool { return slices.Contains(c, "devstack-swarm-arcane") && slices.Contains(c, "up") })
	proxy := slices.IndexFunc(calls, func(c []string) bool { return slices.Contains(c, "devstack-proxy") && slices.Contains(c, "up") })
	if route < 0 || proxy < 0 || route > proxy {
		t.Errorf("calls = %v, want the route started before the proxy", calls)
	}
}

func TestAddArcaneRouteFailsNamingTheBusyProxyPort(t *testing.T) {
	old := portInUse
	portInUse = busy(8080)
	t.Cleanup(func() { portInUse = old })
	var calls [][]string
	s := Stack{run: routeRunner(&calls, map[string]string{}, arcaneRoutePS)}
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
	s := Stack{Name: "shop", run: routeRunner(&calls, map[string]string{}, arcaneRoutePS)}
	if err := s.SyncProxy(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	if composeDown(calls, "devstack-proxy") || !composeUp(calls, "devstack-proxy") {
		t.Errorf("calls = %v, want the proxy kept", calls)
	}
}

func TestRemoveArcaneRouteDetachesThenRemovesTheRouteAndTheProxyWhenNothingElseNeedsIt(t *testing.T) {
	var calls [][]string
	s := Stack{run: routeRunner(&calls, map[string]string{}, "")}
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
	if !composeDown(calls, "devstack-proxy") {
		t.Errorf("calls = %v, want the proxy removed", calls)
	}
}

func TestRemoveArcaneRouteKeepsTheProxyForAProjectThatStillNeedsIt(t *testing.T) {
	var calls [][]string
	s := Stack{run: routeRunner(&calls, map[string]string{}, "shop\tmailpit.shop.localhost\n")}
	if err := s.removeArcaneRoute(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	if composeDown(calls, "devstack-proxy") {
		t.Errorf("calls = %v, want the proxy kept", calls)
	}
}

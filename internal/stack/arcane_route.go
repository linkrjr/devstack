package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/linkrjr/infrastructure/internal/config"
)

// The swarm's Arcane runs in a VM and is reached on the Mac at 127.0.0.1, so
// the proxy serves it through a route container: an idle container whose
// labels send ArcaneHost to the Mac's port. It carries the hosts label like
// any routed container, so the proxy counts it as needing the proxy and
// `devstack down` in other projects leaves both alone.
const (
	// ArcaneHost is the hostname the proxy serves Arcane under.
	ArcaneHost         = "arcane.swarm.localhost"
	arcaneRouteProject = "devstack-swarm-arcane"
	arcaneRouteName    = "devstack-arcane-route"
	// hostGateway is how the proxy container reaches the Mac's loopback.
	hostGateway = "host.docker.internal"
)

// ArcaneProxyURL is where the proxy serves Arcane when it listens on port.
func ArcaneProxyURL(port int) string {
	if port == 80 {
		return "http://" + ArcaneHost
	}
	return "http://" + ArcaneHost + ":" + strconv.Itoa(port)
}

// arcaneRouteDefinition is the route container's Compose file; it sends
// ArcaneHost to the Mac's upstream port.
func arcaneRouteDefinition(upstream int) ([]byte, error) {
	type service struct {
		Image         string            `json:"image"`
		ContainerName string            `json:"container_name"`
		Command       []string          `json:"command"`
		Restart       string            `json:"restart"`
		Labels        map[string]string `json:"labels"`
	}
	const id = "devstack-arcane"
	f := struct {
		Name     string             `json:"name"`
		Services map[string]service `json:"services"`
	}{arcaneRouteProject, map[string]service{"route": {
		// The proxy image is already there and has a shell to idle in.
		Image:         proxyImage,
		ContainerName: arcaneRouteName,
		Command:       []string{"sh", "-c", "exec tail -f /dev/null"},
		Restart:       "unless-stopped",
		Labels: map[string]string{
			"devstack.service":                                         "arcane-route",
			hostsLabel:                                                 ArcaneHost,
			"traefik.enable":                                           "true",
			"traefik.http.routers." + id + ".rule":                     "Host(`" + ArcaneHost + "`)",
			"traefik.http.routers." + id + ".entrypoints":              "web",
			"traefik.http.routers." + id + ".service":                  id,
			"traefik.http.services." + id + ".loadbalancer.server.url": "http://" + hostGateway + ":" + strconv.Itoa(upstream),
		},
	}}}
	return json.MarshalIndent(f, "", "  ")
}

// addArcaneRoute starts the route container and brings the proxy up on proxyPort.
func (s Stack) addArcaneRoute(ctx context.Context, proxyPort, upstream int) error {
	if err := s.checkProxyPort(ctx, proxyPort, portInUse); err != nil {
		return err
	}
	file, err := arcaneRouteDefinition(upstream)
	if err != nil {
		return err
	}
	var out bytes.Buffer
	route := Stack{Name: arcaneRouteProject, run: s.run}
	if err := route.Compose(ctx, file, &out, &out, "up", "--detach", "--quiet-pull"); err != nil {
		return fmt.Errorf("cannot start the Arcane route: %w: %s", err, strings.TrimSpace(out.String()))
	}
	return s.SyncProxy(ctx, proxyPort)
}

// removeArcaneRoute removes the route container, and the proxy when no
// project needs it any more.
func (s Stack) removeArcaneRoute(ctx context.Context, proxyPort int) error {
	var out bytes.Buffer
	route := Stack{Name: arcaneRouteProject, run: s.run}
	// Compose cannot remove a network the proxy is still attached to.
	route.detachProxy(ctx)
	if err := route.Compose(ctx, nil, &out, &out, "down"); err != nil {
		return fmt.Errorf("cannot remove the Arcane route: %w: %s", err, strings.TrimSpace(out.String()))
	}
	return s.SyncProxy(ctx, proxyPort)
}

// AddArcaneRoute serves the Arcane on the Mac's upstream port at ArcaneHost,
// starting the proxy if it is not running, and returns the URL. It needs the
// local Docker daemon.
func AddArcaneRoute(ctx context.Context, upstream int) (string, error) {
	if err := CheckDocker(ctx); err != nil {
		return "", err
	}
	global, err := config.LoadGlobal()
	if err != nil {
		return "", err
	}
	if err := (Stack{run: execDocker}).addArcaneRoute(ctx, global.Proxy.Port, upstream); err != nil {
		return "", err
	}
	return ArcaneProxyURL(global.Proxy.Port), nil
}

// RemoveArcaneRoute removes the Arcane route, and the proxy when no project
// needs it any more. It needs the local Docker daemon.
func RemoveArcaneRoute(ctx context.Context) error {
	if err := CheckDocker(ctx); err != nil {
		return err
	}
	global, err := config.LoadGlobal()
	if err != nil {
		return err
	}
	return (Stack{run: execDocker}).removeArcaneRoute(ctx, global.Proxy.Port)
}

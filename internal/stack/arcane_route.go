package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/swarm"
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

// ConfiguredArcaneProxyURL is ArcaneProxyURL on the proxy port the global
// config sets.
func ConfiguredArcaneProxyURL() (string, error) {
	global, err := config.LoadGlobal()
	if err != nil {
		return "", err
	}
	return ArcaneProxyURL(global.Proxy.Port), nil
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

// pinned runs every docker call on the named context.
func pinned(run runner, name string) runner {
	return func(ctx context.Context, dir string, stdin io.Reader, stdout, stderr io.Writer, args ...string) error {
		return run(ctx, dir, stdin, stdout, stderr, append([]string{"--context", name}, args...)...)
	}
}

// localDocker runs docker against the Mac's own daemon on the context name,
// the one the route was added on. With no name it uses the current context,
// which must not be the swarm's: that one points at a VM, and which context is
// the Mac's cannot be told from here. If the current context cannot be read,
// calls go through unchanged.
func localDocker(ctx context.Context, run runner, name string) (runner, error) {
	if name == "" {
		var out bytes.Buffer
		if err := run(ctx, "", nil, &out, io.Discard, "context", "show"); err != nil {
			return run, nil
		}
		name = strings.TrimSpace(out.String())
		if name == swarm.ContextName {
			return nil, fmt.Errorf("the current docker context is %s, which points at the swarm VMs, and the Mac's own context is not known: run `docker context use <your local context>` first", swarm.ContextName)
		}
		if name == "" {
			return run, nil
		}
	}
	return pinned(run, name), nil
}

// arcaneRouteExists reports whether the route container is there, running or
// not. A Docker that does not answer counts as none.
func (s Stack) arcaneRouteExists(ctx context.Context) bool {
	var out bytes.Buffer
	if err := s.run(ctx, "", nil, &out, io.Discard, "ps", "-aq", "--filter", "name=^"+arcaneRouteName+"$"); err != nil {
		return false
	}
	return strings.TrimSpace(out.String()) != ""
}

// arcaneRouteLeftover says what stays behind when the route cannot be removed.
func arcaneRouteLeftover(err error) error {
	return fmt.Errorf("%w; the route container %s (Compose project %s) is still there and keeps the devstack proxy running: once your local Docker is running and is the current context (`docker context use <your local context>`), run `devstack swarm delete` again", err, arcaneRouteName, arcaneRouteProject)
}

// local is the Mac's own Docker on the context dockerContext (empty: the
// current one), or an error when it is not usable.
func local(ctx context.Context, dockerContext string) (Stack, error) {
	run, err := localDocker(ctx, execDocker, dockerContext)
	if err != nil {
		return Stack{}, err
	}
	if err := check(ctx, exec.LookPath, run); err != nil {
		return Stack{}, err
	}
	return Stack{run: run}, nil
}

// AddArcaneRoute serves the Arcane on the Mac's upstream port at ArcaneHost,
// starting the proxy if it is not running, and returns the URL. It needs the
// local Docker daemon, never the swarm's, on the context dockerContext.
func AddArcaneRoute(ctx context.Context, upstream int, dockerContext string) (string, error) {
	s, err := local(ctx, dockerContext)
	if err != nil {
		return "", err
	}
	global, err := config.LoadGlobal()
	if err != nil {
		return "", err
	}
	if err := s.addArcaneRoute(ctx, global.Proxy.Port, upstream); err != nil {
		return "", err
	}
	return ArcaneProxyURL(global.Proxy.Port), nil
}

// RemoveArcaneRoute removes the Arcane route, and the proxy when no project
// needs it any more. It needs the local Docker daemon, never the swarm's, on the
// context dockerContext; its error names what is left behind.
func RemoveArcaneRoute(ctx context.Context, dockerContext string) error {
	s, err := local(ctx, dockerContext)
	if err != nil {
		return arcaneRouteLeftover(err)
	}
	global, err := config.LoadGlobal()
	if err != nil {
		return arcaneRouteLeftover(err)
	}
	if err := s.removeArcaneRoute(ctx, global.Proxy.Port); err != nil {
		return arcaneRouteLeftover(err)
	}
	return nil
}

// ArcaneRouteExists reports whether a route container is left on the Mac's
// Docker on the context dockerContext, so a later delete can clear one a first
// delete could not. It is one `docker ps`, false when that fails.
func ArcaneRouteExists(ctx context.Context, dockerContext string) bool {
	run := runner(execDocker)
	if dockerContext != "" {
		run = pinned(run, dockerContext)
	}
	// A daemon that is still booting can leave `docker ps` hanging.
	probe, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	return Stack{run: run}.arcaneRouteExists(probe)
}

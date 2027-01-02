package stack

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/linkrjr/devstack/internal/config"
)

// portInUse is swapped in tests. A listener on any local address makes the
// connect succeed; the bind catches sockets a connect cannot see. macOS lets
// only root bind ports below 1024 on 127.0.0.1, which Docker can, so a
// refused bind there says nothing.
var portInUse = func(port int) bool {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	if conn, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
		conn.Close()
		return true
	}
	l, err := net.Listen("tcp", addr)
	if errors.Is(err, syscall.EACCES) {
		return false
	}
	if err != nil {
		return true
	}
	l.Close()
	return false
}

// portConflicts checks every host port the specs publish. Containers in
// running are already ours and keep their ports. It reports all problems at once.
func portConflicts(specs []config.Resolved, running map[string]bool, inUse func(int) bool) error {
	type owner struct{ service, port string }
	seen := map[int]owner{}
	var problems []string
	for _, sp := range specs {
		for _, c := range sp.Containers() {
			if running[c.Name] {
				continue
			}
			for _, p := range c.Ports {
				host := sp.Values.Port[p.Name]
				hint := fmt.Sprintf("devstack.yaml (services: {%s: {ports: {%s: <free port>}}})", sp.Service.Name, p.Name)
				if prev, dup := seen[host]; dup {
					problems = append(problems, fmt.Sprintf("port %d is wanted by both %s (%s) and %s (%s): give one of them another host port in %s",
						host, prev.service, prev.port, sp.Service.Name, p.Name, hint))
					continue
				}
				seen[host] = owner{sp.Service.Name, p.Name}
				if inUse(host) {
					problems = append(problems, fmt.Sprintf("port %d is already in use but %s needs it: free it or set another host port in %s", host, sp.Service.Name, hint))
				}
			}
		}
	}
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(problems, "\n"))
}

// pollInterval is how often Up checks container health; swapped in tests.
var pollInterval = 2 * time.Second

// Up starts the services in specs and returns once every one is healthy and
// every model they list is pulled; pulling is not bound by timeout. Then
// a running superset gets the connections it lacks to the running postgres
// and mysql, whether or not specs start them. A
// service on the host starts nothing: its API must answer, from the host and
// from a container, within timeout.
// Containers already running are left alone, and their ports are not
// treated as conflicts. Progress lines go to progress.
func (s Stack) Up(ctx context.Context, specs []config.Resolved, timeout time.Duration, progress io.Writer) error {
	existing, err := s.Containers(ctx)
	if err != nil {
		return err
	}
	running := map[string]bool{}
	for _, c := range existing {
		running[c.Service] = c.State == "running"
	}
	if err := checkLiteLLMCache(specs, running); err != nil {
		return err
	}
	if err := checkQueueService(specs, running); err != nil {
		return err
	}
	if err := checkNoHostContainers(specs, running); err != nil {
		return err
	}
	if err := portConflicts(specs, running, portInUse); err != nil {
		return err
	}
	// Any container needs the shared project; only routed ones need hostnames.
	proxied := runsContainers(specs)
	global, err := config.LoadGlobal()
	if err != nil {
		return err
	}
	if needsProxy(specs) {
		if err := s.checkHostClash(ctx, specs); err != nil {
			return err
		}
	}
	if proxied {
		if err := s.checkProxyPort(ctx, global.Proxy.Port, portInUse); err != nil {
			return err
		}
	}
	if err := s.checkHostOllama(ctx, specs, timeout, progress); err != nil {
		return err
	}
	if err := checkLiteLLMKeys(specs, running); err != nil {
		return err
	}
	// A stack of host services only has nothing for Compose to run.
	if !slices.ContainsFunc(specs, func(sp config.Resolved) bool { return len(sp.Containers()) > 0 }) {
		return s.pullModels(ctx, specs, progress)
	}
	file, err := Definition(s.Name, specs)
	if err != nil {
		return err
	}
	noModels := liteLLMNoModels(specs, running)
	// Whatever happens, containers that were created get their routes.
	synced := !proxied
	defer func() {
		if !synced {
			_ = s.SyncShared(context.WithoutCancel(ctx), global.Proxy.Port)
		}
	}()

	// Pulling missing images can take far longer than a health check, so it
	// runs before the health timeout starts.
	parent := ctx
	if err := s.buildImages(parent, specs, progress); err != nil {
		return err
	}
	if pullable := pullableServices(specs); len(pullable) > 0 {
		fmt.Fprintln(progress, "  pulling missing images")
		var pullOut bytes.Buffer
		args := append([]string{"pull", "--policy", "missing", "--quiet"}, pullable...)
		if err := s.Compose(parent, file, &pullOut, &pullOut, args...); err != nil {
			if parent.Err() != nil {
				return parent.Err()
			}
			return fmt.Errorf("docker compose pull failed: %w: %s", err, strings.TrimSpace(pullOut.String()))
		}
	}

	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	var composeOut bytes.Buffer
	upDone := make(chan error, 1)
	go func() {
		upDone <- s.Compose(ctx, file, &composeOut, &composeOut, "up", "--detach", "--no-recreate")
	}()

	began := time.Now()
	last := map[string]string{}
	var composeErr error
	composeFinished := false
	tick := time.NewTicker(pollInterval)
	defer tick.Stop()
	for {
		// Poll with the parent context so the final snapshot after the
		// timeout still works and healthy services are not misreported.
		cs, err := s.Containers(parent)
		if err != nil && parent.Err() == nil {
			return err
		}
		states := serviceStates(specs, cs, composeFinished)
		for _, sp := range specs {
			name, st := sp.Service.Name, states[sp.Service.Name]
			if last[name] == st {
				continue
			}
			last[name] = st
			if sp.Host {
				continue
			}
			if st == "healthy" {
				fmt.Fprintf(progress, "  %s: healthy (%s)\n", name, time.Since(began).Round(time.Second))
			} else {
				fmt.Fprintf(progress, "  %s: %s\n", name, st)
			}
		}
		if err == nil && allHealthy(states) {
			// Every container is healthy, so compose is about to return.
			if !composeFinished {
				composeErr = <-upDone
			}
			if composeErr != nil {
				return fmt.Errorf("docker compose up failed: %w: %s", composeErr, strings.TrimSpace(composeOut.String()))
			}
			if proxied {
				synced = true
				if err := s.SyncShared(parent, global.Proxy.Port); err != nil {
					return err
				}
			}
			if noModels {
				printNoModelsNote(progress)
			}
			if err := s.pullModels(parent, specs, progress); err != nil {
				return err
			}
			return s.registerConnections(parent, cs, global.Proxy.Port, progress)
		}
		if parent.Err() != nil {
			return parent.Err()
		}
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			return notHealthy(specs, cs, composeFinished, fmt.Sprintf("not healthy within %s", timeout))
		case composeErr != nil:
			return notHealthy(specs, cs, composeFinished, fmt.Sprintf("docker compose up failed: %v: %s", composeErr, strings.TrimSpace(composeOut.String())))
		case containsState(states, "unhealthy"):
			return notHealthy(specs, cs, composeFinished, "health check failed")
		}
		select {
		case composeErr = <-upDone:
			composeFinished = true
			upDone = nil
		case <-ctx.Done():
		case <-tick.C:
		}
	}
}

// serviceStates folds container health into one state per service:
// "healthy" when all its containers are, "unhealthy" when one reports so
// (or has exited after compose finished), otherwise "starting".
func serviceStates(specs []config.Resolved, cs []Container, composeFinished bool) map[string]string {
	states := map[string]string{}
	for _, sp := range specs {
		st := "healthy"
		for _, c := range containerStates(sp, cs, composeFinished) {
			if c.state == "unhealthy" || (c.state == "starting" && st == "healthy") {
				st = c.state
			}
		}
		states[sp.Service.Name] = st
	}
	return states
}

// containerState is the state of one container a service runs; role is
// the container's catalog.Container.Role.
type containerState struct {
	role, state string
	// waiting is set for a container that has not started because a
	// container it depends on is not healthy yet.
	waiting bool
}

// containerStates is the state of each container the service runs.
func containerStates(sp config.Resolved, cs []Container, composeFinished bool) []containerState {
	byName := map[string]Container{}
	for _, c := range cs {
		byName[c.Service] = c
	}
	var out []containerState
	state := map[string]string{}
	for _, c := range sp.Containers() {
		got, ok := byName[c.Name]
		st := "healthy"
		switch {
		case c.OneShot && ok && got.State == "exited":
			if got.ExitCode != 0 {
				st = "unhealthy"
			}
		case c.OneShot:
			st = "starting"
		case ok && got.Health == "unhealthy", ok && composeFinished && got.State != "running" && got.State != "created":
			st = "unhealthy"
		case !ok || got.State != "running" || got.Health != "healthy":
			st = "starting"
		}
		state[c.Name] = st
		waiting := st == "starting" && !(ok && got.State == "running")
		waiting = waiting && slices.ContainsFunc(c.DependsOn, func(d string) bool { return state[d] != "healthy" })
		out = append(out, containerState{c.Role, st, waiting})
	}
	return out
}

func allHealthy(states map[string]string) bool {
	for _, st := range states {
		if st != "healthy" {
			return false
		}
	}
	return true
}

func containsState(states map[string]string, want string) bool {
	for _, st := range states {
		if st == want {
			return true
		}
	}
	return false
}

// notHealthy names the services that are not healthy, and for a replicating
// one whether its writer, reader or both.
func notHealthy(specs []config.Resolved, cs []Container, composeFinished bool, why string) error {
	var names []string
	for _, sp := range specs {
		name := sp.Service.Name
		worst := serviceStates([]config.Resolved{sp}, cs, composeFinished)[name]
		if worst == "healthy" {
			continue
		}
		// The failed container is the cause; ones merely waiting are not named.
		var roles []string
		for _, c := range containerStates(sp, cs, composeFinished) {
			if c.state == worst && c.role != "" && !c.waiting {
				roles = append(roles, c.role)
			}
		}
		if len(roles) > 0 {
			name += " (" + strings.Join(roles, ", ") + ")"
		}
		names = append(names, name)
	}
	hint := ""
	if slices.Contains(names, "litellm") && strings.HasPrefix(why, "not healthy within") {
		// The first start creates LiteLLM's tables, which can take a minute or more.
		hint = ". LiteLLM's first start can be slow: try a longer `--timeout`"
	}
	if slices.ContainsFunc(names, func(n string) bool { return n == "n8n" || strings.HasPrefix(n, "n8n (") }) && strings.HasPrefix(why, "not healthy within") {
		// The first start runs n8n's database migrations, slower still on postgres.
		hint = ". n8n's first start runs its database migrations and can take a minute or more: try a longer `--timeout`"
	}
	if slices.ContainsFunc(names, func(n string) bool { return n == "activepieces" || strings.HasPrefix(n, "activepieces (") }) && strings.HasPrefix(why, "not healthy within") {
		// The first start runs Activepieces' database migrations and loads its pieces.
		hint = ". Activepieces' first start runs its database migrations and loads its pieces and can take a minute or more: try a longer `--timeout`"
	}
	return fmt.Errorf("%s: %s. Check `devstack logs <service>` and Docker's memory allocation (Docker Desktop, OrbStack or Colima settings)%s", strings.Join(names, ", "), why, hint)
}

// checkNoHostContainers fails when a service meant for the host still has a
// container, which would answer the host checks in its place.
func checkNoHostContainers(specs []config.Resolved, existing map[string]bool) error {
	for _, sp := range specs {
		if !sp.Host {
			continue
		}
		for _, c := range sp.Service.Every() {
			if _, ok := existing[c.Name]; ok {
				return fmt.Errorf("%s: a container for it exists but devstack.yaml runs it on the host: run `devstack down` first", sp.Service.Name)
			}
		}
	}
	return nil
}

// reachCheckImage runs the container side of the host Ollama check; busybox
// is a few MB and has wget.
const reachCheckImage = "busybox:1.37"

// checkHostOllama fails unless the host Ollama of each host spec answers on
// the host and from a container through host.docker.internal.
func (s Stack) checkHostOllama(ctx context.Context, specs []config.Resolved, timeout time.Duration, progress io.Writer) error {
	checkCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for _, sp := range specs {
		if !sp.Host {
			continue
		}
		name, port := sp.Service.Name, sp.Values.Port["api"]
		err := hostOllama(port).reachable(checkCtx)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return fmt.Errorf("%s: the host Ollama does not answer on port %d: start Ollama on the host (or set its port under `ports: {api: <port>}` in devstack.yaml)", name, port)
		}
		var out bytes.Buffer
		url := fmt.Sprintf("http://host.docker.internal:%d", port)
		err = s.run(checkCtx, "", nil, &out, &out, "run", "--rm", "--add-host", "host.docker.internal:host-gateway",
			reachCheckImage, "wget", "-q", "-T", "5", "-O", "/dev/null", url+"/api/tags")
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if checkCtx.Err() != nil {
			return fmt.Errorf("%s: the host Ollama checks did not finish within %s", name, timeout)
		}
		if err != nil {
			// docker itself exits 125-127 when it cannot run the container;
			// a lower exit code is wget not getting an answer.
			var exit *exec.ExitError
			if !errors.As(err, &exit) || exit.ExitCode() >= 125 {
				return fmt.Errorf("%s: cannot run the %s container that checks %s: %s", name, reachCheckImage, url, dockerCause(out.String(), err))
			}
			return fmt.Errorf("%s: a container cannot reach %s: set OLLAMA_HOST=0.0.0.0 for the host Ollama and restart it: %s", name, url, lastLine(out.String(), err))
		}
		fmt.Fprintf(progress, "  %s: host Ollama reachable on port %d\n", name, port)
	}
	return nil
}

// dockerCause is docker's own `docker:` error line, which sits above its
// "Run 'docker run --help'" trailer; without one it is the last output line.
func dockerCause(out string, err error) string {
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "docker:") {
			return strings.TrimSpace(line)
		}
	}
	return lastLine(out, err)
}

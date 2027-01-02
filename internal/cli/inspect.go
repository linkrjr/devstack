package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/linkrjr/devstack/internal/catalog"
	"github.com/linkrjr/devstack/internal/config"
	"github.com/linkrjr/devstack/internal/stack"
)

// Swapped in tests.
var (
	containers           = listContainers
	followLogs           = streamLogs
	hintOut    io.Writer = os.Stderr

	hostOllamaReachable = stack.HostOllamaReachable
)

func listContainers(ctx context.Context, dir string) ([]stack.Container, error) {
	return stack.ForDir(dir).Containers(ctx)
}

func streamLogs(ctx context.Context, dir string, stdout io.Writer, services ...string) error {
	return stack.ForDir(dir).Logs(ctx, stdout, stdout, services...)
}

// projectService is a catalog service present in the current project's
// stack, with its effective settings and state.
type projectService struct {
	config.Resolved
	State string
}

// projectServices lists the services in the current folder's stack in
// catalog order. Overrides come from the folder's devstack.yaml.
func projectServices() ([]projectService, error) {
	dir, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	cs, err := containers(context.Background(), dir)
	if err != nil {
		return nil, err
	}
	states := serviceStates(cs)
	file, err := config.Load(dir)
	if err != nil {
		return nil, noContainersOr(states, err)
	}
	// A service on the host has no container, so only the config says it
	// exists; a container, if there is one, wins.
	fromFile, err := config.Resolve(nil, file)
	if err != nil {
		return nil, noContainersOr(states, err)
	}
	onHost := map[string]bool{}
	for _, r := range fromFile {
		if _, ok := states[r.Service.Name]; r.Host && !ok {
			states[r.Service.Name] = hostState(r)
			onHost[r.Service.Name] = true
		}
	}
	if len(states) == 0 {
		return nil, nil
	}
	var names []string
	for n := range states {
		names = append(names, n)
	}
	// Naming the services makes them win over the file's service list, so a
	// service started from the command line still gets the file's overrides.
	resolved, err := config.Resolve(names, file)
	if err != nil {
		return nil, err
	}
	var recorded map[string]stack.Settings
	if needsRecordedSettings(resolved, states) {
		if recorded, err = settingsOf(context.Background(), dir); err != nil {
			return nil, err
		}
	}
	var out []projectService
	for _, r := range resolved {
		// Replication is a startup choice the config file may not record, so
		// the running reader is what says the service is replicating.
		r.Replica = r.Service.Replica != nil && hasContainers(cs, []string{r.Service.Replica.Reader.Name})
		r.Host = onHost[r.Service.Name]
		useRecordedFloci(&r, recorded)
		useRecordedDatabase(&r, recorded)
		useRecordedOptions(&r, recorded)
		out = append(out, projectService{r, states[r.Service.Name]})
	}
	resolvedOut := make([]config.Resolved, len(out))
	for i := range out {
		resolvedOut[i] = out[i].Resolved
	}
	if err := expose(resolvedOut, dir); err != nil {
		return nil, err
	}
	// Services that are down or do not answer route nothing.
	var active []config.Resolved
	for i, r := range resolvedOut {
		if out[i].State != "stopped" && out[i].State != "unreachable" {
			active = append(active, r)
		}
	}
	setRouted(resolvedOut, active, recorded)
	for i := range out {
		out[i].Resolved = resolvedOut[i]
	}
	return out, nil
}

// needsRecordedSettings reports whether a running service's startup choices
// (floci's cloud, a service's database) are only on its containers.
func needsRecordedSettings(resolved []config.Resolved, states map[string]string) bool {
	return slices.ContainsFunc(resolved, func(r config.Resolved) bool {
		_, running := states[r.Service.Name]
		return running && (r.Service.Name == "floci" || len(r.Service.Databases) > 0)
	})
}

// useRecordedDatabase sets the database a service was started with, which
// the config file may say otherwise about, or nothing.
func useRecordedDatabase(r *config.Resolved, recorded map[string]stack.Settings) {
	if st, ok := recorded[r.Service.Name]; ok {
		if _, known := r.Service.Database(st.Database); known && st.Database != "" {
			r.Database = st.Database
		}
	}
}

// useRecordedOptions sets whether a running service caches its responses and
// sends traces to what it was started with: the config file may say otherwise
// about the cache, and traces follow from the stack at the time.
func useRecordedOptions(r *config.Resolved, recorded map[string]stack.Settings) {
	if st, ok := recorded[r.Service.Name]; ok {
		if r.Service.Cache != nil {
			r.Cache = st.Cache
		}
		if r.Service.Traces != nil {
			r.Traces = st.Traces
		}
		if r.Service.Queue != nil {
			r.Queue, r.Workers = st.Queue, st.Workers
			if st.Workflows != "" {
				r.WorkflowsFolder = st.Workflows
			}
		}
		if r.Service.Mail != nil {
			r.Mail = st.Mail
		}
		if r.Service.Name == "litellm" {
			r.Values.Routed = st.Routed
		}
	}
}

// useRecordedFloci sets a floci selection to the cloud and regions its
// containers were started with, keeping the version, ports and credentials
// they recorded. The config file may say otherwise, or nothing.
func useRecordedFloci(r *config.Resolved, recorded map[string]stack.Settings) {
	st, ok := recorded[r.Service.Name]
	if !ok || st.Cloud == "" || r.Service.Cloud == "" {
		return
	}
	if _, known := catalog.CloudByName(st.Cloud); !known || len(st.Regions) != 2 {
		return
	}
	r.SetFloci(st.Cloud, st.Regions, st.MultiRegion)
	r.Version = st.Version
	maps.Copy(r.Values.Port, st.Ports)
	maps.Copy(r.Values.Cred, st.Credentials)
}

// noContainersOr is err, except that a project with no containers has
// nothing to inspect and so nothing to fail on.
func noContainersOr(states map[string]string, err error) error {
	if len(states) == 0 {
		return nil
	}
	return err
}

// hostState is "running" when the host service answers, else "unreachable".
func hostState(r config.Resolved) string {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if hostOllamaReachable(ctx, r.Values.Port["api"]) {
		return "running"
	}
	return "unreachable"
}

// serviceStates folds container states into one state per catalog service:
// running, starting, unhealthy or stopped. Containers that belong to no
// catalog service, and one-shot containers that finished, are ignored.
func serviceStates(cs []stack.Container) map[string]string {
	owner := containerOwners(cs)
	oneShot := map[string]bool{}
	for _, s := range catalog.All() {
		for _, c := range s.Every() {
			oneShot[c.Name] = c.OneShot
		}
	}
	// running, starting, unhealthy, stopped counts per service.
	type tally struct{ running, starting, unhealthy, stopped int }
	tallies := map[string]*tally{}
	for _, c := range cs {
		name, ok := owner[c.Service]
		if !ok || (oneShot[c.Service] && c.State == "exited" && c.ExitCode == 0) {
			continue
		}
		t := tallies[name]
		if t == nil {
			t = &tally{}
			tallies[name] = t
		}
		switch {
		// "created" is a container Compose has yet to start (waiting on a dependency).
		case c.State == "created" || c.State == "restarting":
			t.starting++
		case c.State != "running":
			t.stopped++
		case c.Health == "unhealthy":
			t.unhealthy++
		case c.Health == "starting":
			t.starting++
		default:
			t.running++
		}
	}
	out := map[string]string{}
	for name, t := range tallies {
		switch {
		case t.unhealthy > 0 || (t.stopped > 0 && t.running+t.starting > 0):
			out[name] = "unhealthy"
		case t.stopped > 0:
			out[name] = "stopped"
		case t.starting > 0:
			out[name] = "starting"
		default:
			out[name] = "running"
		}
	}
	return out
}

// containerOwners maps each container of cs that belongs to a catalog
// service to that service's name.
func containerOwners(cs []stack.Container) map[string]string {
	owner := map[string]string{}
	for _, s := range catalog.All() {
		for _, c := range s.Every() {
			owner[c.Name] = s.Name
		}
	}
	for _, c := range cs {
		// floci's containers are named after the regions it was started with.
		if catalog.IsFlociContainer(c.Service) {
			owner[c.Service] = "floci"
		}
	}
	return owner
}

func status(args []string, stdout io.Writer) error {
	if len(args) > 0 {
		return errors.New("usage: devstack status")
	}
	svcs, err := projectServices()
	if err != nil {
		return err
	}
	if len(svcs) == 0 {
		fmt.Fprintln(stdout, "No services running in this project.")
		return nil
	}
	var cs []stack.Container
	if slices.ContainsFunc(svcs, func(s projectService) bool { return s.Service.Queue != nil }) {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		if cs, err = containers(context.Background(), dir); err != nil {
			return err
		}
	}
	specs := make([]config.Resolved, len(svcs))
	for i, s := range svcs {
		specs[i] = s.Resolved
		state := s.State
		if s.Host {
			state += ", host"
		}
		fmt.Fprintf(stdout, "%s (%s)\n", s.Service.Name, state)
		for _, d := range s.Connection() {
			v, err := catalog.Render(d.Template, s.Values)
			if err != nil {
				return fmt.Errorf("%s %s: %w", s.Service.Name, d.Label, err)
			}
			fmt.Fprintf(stdout, "  %s: %s\n", d.Label, v)
		}
		for _, w := range workerStates(s.Service, cs) {
			fmt.Fprintf(stdout, "  %s: %s\n", w.name, w.state)
		}
	}
	return printDashboard(stdout, specs)
}

// workerState is a worker container of a service and its state.
type workerState struct{ name, state string }

// workerStates lists the worker containers of s that exist in cs.
func workerStates(s catalog.Service, cs []stack.Container) []workerState {
	var out []workerState
	for _, c := range s.Every() {
		if c.Role != "worker" {
			continue
		}
		for _, got := range cs {
			if got.Service == c.Name {
				out = append(out, workerState{c.Name, serviceStates([]stack.Container{got})[s.Name]})
			}
		}
	}
	return out
}

func env(args []string, stdout io.Writer) error {
	if len(args) > 0 {
		return errors.New("usage: devstack env")
	}
	svcs, err := projectServices()
	if err != nil {
		return err
	}
	for _, s := range svcs {
		if s.State == "stopped" {
			continue
		}
		for _, e := range s.Env() {
			v, err := catalog.Render(e.Template, s.Values)
			if err != nil {
				return fmt.Errorf("%s %s: %w", s.Service.Name, e.Key, err)
			}
			fmt.Fprintln(stdout, envLine(e.Key, v))
		}
	}
	return nil
}

// envLine is KEY=VALUE for a .env file, quoted only when the value would be misread.
func envLine(key, value string) string {
	if !strings.ContainsAny(value, " \t#'\"$\\`;") {
		return key + "=" + value
	}
	if !strings.Contains(value, "'") {
		return key + "='" + value + "'"
	}
	return key + `="` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "$", `\$`).Replace(value) + `"`
}

func logs(args []string, stdout io.Writer) error {
	var svcs []config.Resolved
	if len(args) > 0 {
		var err error
		if svcs, err = config.Resolve(args, nil); err != nil {
			return err
		}
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	cs, err := containers(context.Background(), dir)
	if err != nil {
		return err
	}
	var containerNames []string
	owner := containerOwners(cs)
	for _, s := range svcs {
		for _, c := range s.Service.Every() {
			// A reader exists only in projects started with replication, a
			// worker only with queue mode, a one-shot only with its database
			// option, and floci's containers are named after the regions it runs.
			if (c.Role != "reader" && c.Role != "worker" && !c.OneShot && s.Service.Cloud == "") || hasContainers(cs, []string{c.Name}) {
				containerNames = append(containerNames, c.Name)
			}
		}
		// floci's containers depend on how it was started.
		for _, c := range cs {
			if owner[c.Service] == s.Service.Name && !slices.Contains(containerNames, c.Service) {
				containerNames = append(containerNames, c.Service)
			}
		}
	}
	if !hasContainers(cs, containerNames) {
		if len(args) == 0 {
			fmt.Fprintln(hintOut, "No containers in this project; start services with `devstack up`")
		} else {
			names := strings.Join(args, " ")
			fmt.Fprintf(hintOut, "No containers for %s in this project; start it with `devstack up %s`\n", names, names)
		}
		return nil
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	err = followLogs(ctx, dir, stdout, containerNames...)
	if ctx.Err() != nil {
		// Ctrl-C ends the stream; compose's "exit status 255" is not an error.
		return nil
	}
	return err
}

// hasContainers reports whether the project has a container of one of the
// named compose services, or any container when none are named.
func hasContainers(cs []stack.Container, names []string) bool {
	if len(names) == 0 {
		return len(cs) > 0
	}
	for _, c := range cs {
		if slices.Contains(names, c.Service) {
			return true
		}
	}
	return false
}

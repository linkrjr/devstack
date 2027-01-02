package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/linkrjr/devstack/internal/catalog"
	"github.com/linkrjr/devstack/internal/config"
)

// The shared project holds what every devstack project uses, in a Compose
// project of its own: one Traefik that serves each project's HTTP routes by
// hostname on one host port, finding them from container labels, and joins
// each project's network under those hostnames so containers there reach the
// same URLs.
const (
	sharedProject = "devstack-shared"
	// oldProxyProject is what older devstacks called the shared project.
	oldProxyProject = "devstack-proxy"
	proxyContainer  = "devstack-proxy"
	proxyImage      = "traefik:v3.7.18"
	proxyPortLabel  = "devstack.proxy.port"
	// DashboardHost serves the proxy's dashboard.
	DashboardHost = "traefik.localhost"
)

var invalidLabelChars = regexp.MustCompile(`[^a-z0-9-]+`)

// ProxyLabel is how the project folder dir appears in proxy hostnames
// (<service>.<label>.localhost): its name, lowercased, with anything but
// letters, digits and dashes turned into dashes.
func ProxyLabel(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		abs = dir
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	label := strings.Trim(invalidLabelChars.ReplaceAllString(strings.ToLower(filepath.Base(abs)), "-"), "-")
	// A DNS label is at most 63 characters.
	if len(label) > 63 {
		label = strings.TrimRight(label[:63], "-")
	}
	if label == "" {
		label = "project"
	}
	return label
}

// sharedDefinition is the shared project's Compose file: the proxy, publishing
// port on both loopback addresses because *.localhost may resolve to either,
// and the Homepage dashboard with its config in configDir.
func sharedDefinition(port int, configDir string) ([]byte, error) {
	type service struct {
		Image         string            `json:"image"`
		ContainerName string            `json:"container_name"`
		Command       []string          `json:"command,omitempty"`
		Ports         []string          `json:"ports,omitempty"`
		Volumes       []string          `json:"volumes,omitempty"`
		ExtraHosts    []string          `json:"extra_hosts,omitempty"`
		Environment   map[string]string `json:"environment,omitempty"`
		Labels        map[string]string `json:"labels"`
	}
	f := struct {
		Name     string             `json:"name"`
		Services map[string]service `json:"services"`
	}{sharedProject, map[string]service{"homepage": {
		Image:         homepageImage,
		ContainerName: homepageContainer,
		Volumes:       []string{configDir + ":/app/config"},
		Environment: map[string]string{
			"HOMEPAGE_ALLOWED_HOSTS": fmt.Sprintf("%s,%s:%d", HomeHost, HomeHost, port),
		},
		Labels: map[string]string{
			"devstack.service":                                             "home",
			"traefik.enable":                                               "true",
			"traefik.http.routers.devstack-home.rule":                      "Host(`" + HomeHost + "`)",
			"traefik.http.routers.devstack-home.entrypoints":               "web",
			"traefik.http.routers.devstack-home.service":                   "devstack-home",
			"traefik.http.services.devstack-home.loadbalancer.server.port": "3000",
		},
	}, dockerFilterService: {
		Image:         dockerFilterImage,
		ContainerName: dockerFilterContainer,
		Volumes: []string{
			dockerSocket + ":" + dockerSocket + ":ro",
			filepath.Join(configDir, dockerFilterFile) + ":/etc/nginx/nginx.conf:ro",
		},
		Labels: map[string]string{"devstack.service": "home-filter"},
	}, "traefik": {
		Image:         proxyImage,
		ContainerName: proxyContainer,
		Command: []string{
			"--providers.docker=true",
			"--providers.docker.exposedbydefault=false",
			// Only devstack's containers, not other tools' Traefik labels.
			"--providers.docker.constraints=LabelRegex(`devstack.service`, `.+`)",
			"--entrypoints.web.address=:80",
			"--api.dashboard=true",
		},
		Ports:   []string{fmt.Sprintf("127.0.0.1:%d:80", port), fmt.Sprintf("[::1]:%d:80", port)},
		Volumes: []string{dockerSocket + ":" + dockerSocket + ":ro"},
		// The Arcane route sends traffic to the Mac's loopback through this name.
		ExtraHosts: []string{"host.docker.internal:host-gateway"},
		Labels: map[string]string{
			proxyPortLabel:     strconv.Itoa(port),
			"devstack.service": "proxy",
			"traefik.enable":   "true",
			"traefik.http.routers.devstack-dashboard.rule":        "Host(`" + DashboardHost + "`)",
			"traefik.http.routers.devstack-dashboard.entrypoints": "web",
			"traefik.http.routers.devstack-dashboard.service":     "api@internal",
		},
	}}}
	return json.MarshalIndent(f, "", "  ")
}

// needsProxy reports whether any spec runs a container with routes.
func needsProxy(specs []config.Resolved) bool {
	return slices.ContainsFunc(specs, func(sp config.Resolved) bool { return len(routes(sp)) > 0 })
}

// routes are the routes of the containers sp runs.
func routes(sp config.Resolved) []catalog.Route {
	var out []catalog.Route
	for _, c := range sp.Containers() {
		out = append(out, c.Routes...)
	}
	return out
}

// runsContainers reports whether any spec runs a container, so the shared
// project has to be up for it.
func runsContainers(specs []config.Resolved) bool {
	return slices.ContainsFunc(specs, func(sp config.Resolved) bool { return len(sp.Containers()) > 0 })
}

// routedProjects maps each Compose project with routed containers, running
// or not, to their proxy hostnames.
func (s Stack) routedProjects(ctx context.Context) (map[string][]string, error) {
	all, _, err := s.devstackProjects(ctx)
	if err != nil {
		return nil, err
	}
	for project, hosts := range all {
		if len(hosts) == 0 {
			delete(all, project)
		}
	}
	return all, nil
}

// devstackProjects maps each Compose project with a devstack container,
// running or not, to its proxy hostnames (none for a project without routes),
// and lists the dashboard groups those containers are labelled with, sorted.
// The shared project itself, and the one older devstacks called it, are not
// devstack projects: they are what the others need.
func (s Stack) devstackProjects(ctx context.Context) (map[string][]string, []string, error) {
	var out, errb bytes.Buffer
	if err := s.run(ctx, "", nil, &out, &errb, "ps", "-a", "--filter", "label=devstack.service",
		"--format", `{{.Label "com.docker.compose.project"}}`+"\t"+`{{.Label "`+hostsLabel+`"}}`+"\t"+`{{.Label "`+homepageGroupLabel+`"}}`); err != nil {
		return nil, nil, fmt.Errorf("cannot list containers: %w: %s", err, strings.TrimSpace(errb.String()))
	}
	projects := map[string][]string{}
	var groups []string
	// Only newlines are trimmed: a project without routes ends its line with a tab.
	for _, line := range strings.Split(strings.Trim(out.String(), "\r\n"), "\n") {
		cols := strings.SplitN(line, "\t", 3)
		if len(cols) < 2 || cols[0] == "" || cols[0] == sharedProject || cols[0] == oldProxyProject {
			continue
		}
		project := cols[0]
		projects[project] = projects[project]
		for _, h := range strings.Split(cols[1], ",") {
			if h != "" && !slices.Contains(projects[project], h) {
				projects[project] = append(projects[project], h)
			}
		}
		if len(cols) == 3 && cols[2] != "" && !slices.Contains(groups, cols[2]) {
			groups = append(groups, cols[2])
		}
	}
	sort.Strings(groups)
	return projects, groups, nil
}

// checkHostClash fails when another project, from a folder with the same
// name, already has one of the hostnames specs would take.
func (s Stack) checkHostClash(ctx context.Context, specs []config.Resolved) error {
	projects, err := s.routedProjects(ctx)
	if err != nil {
		return err
	}
	for project, hosts := range projects {
		if project == s.Name {
			continue
		}
		for _, sp := range specs {
			for _, r := range routes(sp) {
				if h := catalog.HostName(r.Sub, s.Host); slices.Contains(hosts, h) {
					return fmt.Errorf("%s: %s is already served for another project folder named %q (Compose project %s): stop it with `devstack down` there, or rename one of the folders", sp.Service.Name, h, s.Host, project)
				}
			}
		}
	}
	return nil
}

// proxyPort is the host port the running proxy publishes, 0 when it is not running.
func (s Stack) proxyPort(ctx context.Context) int {
	var out bytes.Buffer
	if err := s.run(ctx, "", nil, &out, io.Discard, "inspect", "--format",
		`{{.State.Running}} {{index .Config.Labels "`+proxyPortLabel+`"}}`, proxyContainer); err != nil {
		return 0
	}
	running, port, _ := strings.Cut(strings.TrimSpace(out.String()), " ")
	if running != "true" {
		return 0
	}
	p, _ := strconv.Atoi(port)
	return p
}

// checkProxyPort fails when the proxy must take port but something else has it.
func (s Stack) checkProxyPort(ctx context.Context, port int, inUse func(int) bool) error {
	if s.proxyPort(ctx) == port || !inUse(port) {
		return nil
	}
	path, _ := config.GlobalPath()
	return fmt.Errorf("port %d is already in use but the devstack proxy needs it: free it or set another port in %s (proxy: {port: <free port>})", port, path)
}

// removeOldProxy removes the Compose project older devstacks ran the proxy
// in, which would clash with the shared project on its container name and
// port. One listing tells whether it is there.
func (s Stack) removeOldProxy(ctx context.Context) error {
	var out, errb bytes.Buffer
	if err := s.run(ctx, "", nil, &out, &errb, "compose", "ls", "--all", "--format", "json"); err != nil {
		return fmt.Errorf("cannot list Compose projects: %w: %s", err, strings.TrimSpace(errb.String()))
	}
	if strings.TrimSpace(out.String()) == "" {
		return nil
	}
	var listed []struct{ Name string }
	if err := json.Unmarshal(out.Bytes(), &listed); err != nil {
		return fmt.Errorf("cannot read the list of Compose projects: %w", err)
	}
	if !slices.ContainsFunc(listed, func(p struct{ Name string }) bool { return p.Name == oldProxyProject }) {
		return nil
	}
	out.Reset()
	if err := (Stack{Name: oldProxyProject, run: s.run}).Compose(ctx, nil, &out, &out, "down"); err != nil {
		return fmt.Errorf("cannot remove the old %s project: %w: %s: remove it with `docker compose -p %s down`", oldProxyProject, err, strings.TrimSpace(out.String()), oldProxyProject)
	}
	return nil
}

// SyncShared brings the shared project in line with the devstack projects:
// it starts it (or recreates the proxy on a new port) while any project has
// containers, attaches the proxy to each project's network that has routed
// containers under that project's hostnames, detaches it from the others,
// and removes the shared project when no project needs it. It first removes
// the project older devstacks ran the proxy in.
func (s Stack) SyncShared(ctx context.Context, port int) error {
	if err := s.removeOldProxy(ctx); err != nil {
		return err
	}
	all, groups, err := s.devstackProjects(ctx)
	if err != nil {
		return err
	}
	projects := map[string][]string{}
	for p, hosts := range all {
		if len(hosts) > 0 {
			projects[p] = hosts
		}
	}
	shared := Stack{Name: sharedProject, run: s.run}
	var out bytes.Buffer
	if len(all) == 0 {
		if err := shared.Compose(ctx, nil, &out, &out, "down"); err != nil {
			return fmt.Errorf("cannot stop the devstack proxy: %w: %s", err, strings.TrimSpace(out.String()))
		}
		return nil
	}
	configDir, err := writeHomepageConfig(groups)
	if err != nil {
		return err
	}
	file, err := sharedDefinition(port, configDir)
	if err != nil {
		return err
	}
	if err := shared.Compose(ctx, file, &out, &out, "up", "--detach", "--quiet-pull"); err != nil {
		return fmt.Errorf("cannot start the devstack proxy: %w: %s", err, strings.TrimSpace(out.String()))
	}
	attached, err := s.proxyNetworks(ctx)
	if err != nil {
		return err
	}
	want := map[string]bool{sharedProject + "_default": true}
	names := make([]string, 0, len(projects))
	for p := range projects {
		names = append(names, p)
	}
	sort.Strings(names)
	for _, project := range names {
		network, hosts := project+"_default", projects[project]
		want[network] = true
		aliases, ok := attached[network]
		if ok && !slices.ContainsFunc(hosts, func(h string) bool { return !slices.Contains(aliases, h) }) {
			continue
		}
		if ok {
			if err := s.docker(ctx, "network", "disconnect", "--force", network, proxyContainer); err != nil {
				return err
			}
		}
		args := []string{"network", "connect"}
		for _, h := range hosts {
			args = append(args, "--alias", h)
		}
		if err := s.docker(ctx, append(args, network, proxyContainer)...); err != nil {
			return err
		}
	}
	for network := range attached {
		if !want[network] {
			if err := s.docker(ctx, "network", "disconnect", "--force", network, proxyContainer); err != nil {
				return err
			}
		}
	}
	return nil
}

// proxyNetworks maps the networks the proxy is attached to, to its aliases there.
func (s Stack) proxyNetworks(ctx context.Context) (map[string][]string, error) {
	var out, errb bytes.Buffer
	if err := s.run(ctx, "", nil, &out, &errb, "inspect", "--format", "{{json .NetworkSettings.Networks}}", proxyContainer); err != nil {
		return nil, fmt.Errorf("cannot inspect the devstack proxy: %w: %s", err, strings.TrimSpace(errb.String()))
	}
	var networks map[string]struct{ Aliases []string }
	if err := json.Unmarshal(out.Bytes(), &networks); err != nil {
		return nil, fmt.Errorf("cannot read the devstack proxy's networks: %w", err)
	}
	attached := map[string][]string{}
	for n, v := range networks {
		attached[n] = v.Aliases
	}
	return attached, nil
}

// detachProxy detaches the proxy from the project's network so Compose can
// remove the network. A proxy that is not attached, or not running, is fine.
func (s Stack) detachProxy(ctx context.Context) {
	_ = s.run(ctx, "", nil, io.Discard, io.Discard, "network", "disconnect", "--force", s.Network(), proxyContainer)
}

// docker runs a docker command, failing with its output.
func (s Stack) docker(ctx context.Context, args ...string) error {
	var out bytes.Buffer
	if err := s.run(ctx, "", nil, &out, &out, args...); err != nil {
		return fmt.Errorf("docker %s failed: %w: %s", strings.Join(args[:2], " "), err, strings.TrimSpace(out.String()))
	}
	return nil
}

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

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
)

// The shared proxy is one Traefik for every project, in a Compose project of
// its own. It serves each project's HTTP routes by hostname on one host port,
// finding them from container labels, and joins each project's network under
// those hostnames so containers there reach the same URLs.
const (
	proxyProject   = "devstack-proxy"
	proxyContainer = "devstack-proxy"
	proxyImage     = "traefik:v3.7.18"
	proxyPortLabel = "devstack.proxy.port"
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

// proxyDefinition is the proxy's Compose file, publishing port on both
// loopback addresses because *.localhost may resolve to either.
func proxyDefinition(port int) ([]byte, error) {
	type service struct {
		Image         string            `json:"image"`
		ContainerName string            `json:"container_name"`
		Command       []string          `json:"command"`
		Ports         []string          `json:"ports"`
		Volumes       []string          `json:"volumes"`
		ExtraHosts    []string          `json:"extra_hosts"`
		Labels        map[string]string `json:"labels"`
	}
	f := struct {
		Name     string             `json:"name"`
		Services map[string]service `json:"services"`
	}{proxyProject, map[string]service{"traefik": {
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

// routedProjects maps each Compose project with routed containers, running
// or not, to their proxy hostnames.
func (s Stack) routedProjects(ctx context.Context) (map[string][]string, error) {
	var out, errb bytes.Buffer
	if err := s.run(ctx, "", nil, &out, &errb, "ps", "-a", "--filter", "label="+hostsLabel,
		"--format", `{{.Label "com.docker.compose.project"}}`+"\t"+`{{.Label "`+hostsLabel+`"}}`); err != nil {
		return nil, fmt.Errorf("cannot list containers: %w: %s", err, strings.TrimSpace(errb.String()))
	}
	projects := map[string][]string{}
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		project, hosts, ok := strings.Cut(line, "\t")
		if !ok || project == "" {
			continue
		}
		for _, h := range strings.Split(hosts, ",") {
			if h != "" && !slices.Contains(projects[project], h) {
				projects[project] = append(projects[project], h)
			}
		}
	}
	return projects, nil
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

// SyncProxy brings the shared proxy in line with the projects that have
// routed containers: it starts it (or recreates it on a new port), attaches
// it to each such project's network under that project's hostnames, detaches
// it from the others, and removes it when no project needs it.
func (s Stack) SyncProxy(ctx context.Context, port int) error {
	projects, err := s.routedProjects(ctx)
	if err != nil {
		return err
	}
	proxy := Stack{Name: proxyProject, run: s.run}
	var out bytes.Buffer
	if len(projects) == 0 {
		if err := proxy.Compose(ctx, nil, &out, &out, "down"); err != nil {
			return fmt.Errorf("cannot stop the devstack proxy: %w: %s", err, strings.TrimSpace(out.String()))
		}
		return nil
	}
	file, err := proxyDefinition(port)
	if err != nil {
		return err
	}
	if err := proxy.Compose(ctx, file, &out, &out, "up", "--detach", "--quiet-pull"); err != nil {
		return fmt.Errorf("cannot start the devstack proxy: %w: %s", err, strings.TrimSpace(out.String()))
	}
	attached, err := s.proxyNetworks(ctx)
	if err != nil {
		return err
	}
	want := map[string]bool{proxyProject + "_default": true}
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

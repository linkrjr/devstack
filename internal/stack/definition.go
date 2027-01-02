// Package stack builds and runs the per-project Docker Compose stack.
package stack

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/linkrjr/devstack/internal/catalog"
	"github.com/linkrjr/devstack/internal/config"
)

type composeFile struct {
	Name     string                    `json:"name"`
	Services map[string]composeService `json:"services"`
	Volumes  map[string]struct{}       `json:"volumes,omitempty"`
}

type composeService struct {
	Image       string                       `json:"image"`
	Entrypoint  []string                     `json:"entrypoint,omitempty"`
	Ports       []string                     `json:"ports,omitempty"`
	Environment map[string]string            `json:"environment,omitempty"`
	Volumes     []string                     `json:"volumes,omitempty"`
	Labels      map[string]string            `json:"labels"`
	ExtraHosts  []string                     `json:"extra_hosts"`
	DependsOn   map[string]composeDependency `json:"depends_on,omitempty"`
	Healthcheck *composeHealthcheck          `json:"healthcheck,omitempty"`
}

type composeDependency struct {
	Condition string `json:"condition"`
}

type composeHealthcheck struct {
	Test        []string `json:"test"`
	Interval    string   `json:"interval"`
	Timeout     string   `json:"timeout"`
	Retries     int      `json:"retries"`
	StartPeriod string   `json:"start_period"`
}

// Definition returns the Compose file for specs as JSON, which Compose
// reads as YAML. Pipe it to `docker compose -f -`.
func Definition(project string, specs []config.Resolved) ([]byte, error) {
	f := composeFile{Name: project, Services: map[string]composeService{}}
	oneShot := map[string]bool{}
	for _, sp := range specs {
		for _, c := range sp.Containers() {
			oneShot[c.Name] = c.OneShot
		}
	}
	for _, sp := range specs {
		if err := linkDatabase(&sp, specs); err != nil {
			return nil, err
		}
		// A service that sends traces does so when the receiving service is in the stack.
		if t := sp.Service.Traces; t != nil && slices.ContainsFunc(specs, func(o config.Resolved) bool { return o.Service.Name == t.Service }) {
			sp.Traces = true
		}
		// A service that sends email does so when the receiving service is in the stack.
		if m := sp.Service.Mail; m != nil && slices.ContainsFunc(specs, func(o config.Resolved) bool { return o.Service.Name == m.Service }) {
			sp.Mail = true
		}
		if sp.Service.Name == "litellm" {
			// What litellm is created routing, for up and status to print later.
			sp.Values.Routed = LiteLLMModelNames(specs)
		}
		for _, c := range sp.Containers() {
			svc, err := containerService(project, sp, c, imageVersion(c, sp, specs), oneShot)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", sp.Service.Name, err)
			}
			if c.Name == "litellm" {
				if err := addLiteLLMConfig(&svc, sp, specs); err != nil {
					return nil, err
				}
			}
			f.Services[c.Name] = svc
			if c.Volume != "" {
				if f.Volumes == nil {
					f.Volumes = map[string]struct{}{}
				}
				f.Volumes[volumeName(c)] = struct{}{}
			}
		}
	}
	return json.MarshalIndent(f, "", "  ")
}

// linkDatabase sets sp's {{.DB}} values to the database service it keeps
// its data in, which must be one of specs.
func linkDatabase(sp *config.Resolved, specs []config.Resolved) error {
	name := sp.DatabaseService().Service
	if name == "" {
		return nil
	}
	for _, db := range specs {
		if db.Service.Name != name {
			continue
		}
		c := db.Service.Containers[0]
		sp.Values.DB = maps.Clone(db.Values.Cred)
		sp.Values.DB["host"], sp.Values.DB["port"] = c.Name, strconv.Itoa(c.Ports[0].Container)
		return nil
	}
	return fmt.Errorf("%s: keeps its data in %s, which is not part of the stack", sp.Service.Name, name)
}

// imageVersion is the version that tags c's image (see catalog.Container.VersionOf).
func imageVersion(c catalog.Container, sp config.Resolved, specs []config.Resolved) string {
	if c.VersionOf == "" {
		return sp.Version
	}
	for _, o := range specs {
		if o.Service.Name == c.VersionOf {
			return o.Version
		}
	}
	for _, s := range catalog.All() {
		if s.Name == c.VersionOf {
			return s.Version
		}
	}
	return sp.Version
}

func volumeName(c catalog.Container) string {
	if c.VolumeName != "" {
		return c.VolumeName
	}
	return c.Name + "-data"
}

func containerService(project string, sp config.Resolved, c catalog.Container, version string, oneShot map[string]bool) (composeService, error) {
	st := Settings{Version: sp.Version, Ports: sp.Values.Port, Credentials: recordedCredentials(sp), Database: sp.Database, Queue: sp.Queue, Workers: sp.Workers, Workflows: sp.WorkflowsFolder, PasswordSet: ownerPasswordSet(sp), Cache: sp.Cache, Traces: sp.Traces, Mail: sp.Mail, Routed: sp.Values.Routed}
	if sp.Service.Cloud != "" {
		st.Cloud, st.Regions, st.MultiRegion = sp.Service.Cloud, sp.Regions, sp.MultiRegion
	}
	settings, err := json.Marshal(st)
	if err != nil {
		return composeService{}, err
	}
	svc := composeService{
		Image:      c.Ref(version),
		Entrypoint: escapeAll(c.Entrypoint),
		Labels:     map[string]string{"devstack.service": sp.Service.Name, settingsLabel: escape(string(settings))},
		// Lets containers reach the host on Docker Desktop, OrbStack and Colima (a host Ollama).
		ExtraHosts: []string{"host.docker.internal:host-gateway"},
	}
	// A one-shot container is done when it exits, so it has no health check.
	if !c.OneShot {
		svc.Healthcheck = &composeHealthcheck{
			Test:     escapeAll(c.HealthCheck),
			Interval: "2s", Timeout: "5s", Retries: 5,
			// Probe failures during boot do not count; Up's timeout, not Docker's, decides when to give up.
			StartPeriod: "120s",
		}
	}
	for _, p := range c.Ports {
		svc.Ports = append(svc.Ports, fmt.Sprintf("127.0.0.1:%d:%d", sp.Values.Port[p.Name], p.Container))
	}
	if len(c.Env) > 0 {
		svc.Environment = map[string]string{}
	}
	for _, e := range c.Env {
		v, err := catalog.Render(e.Template, sp.Values)
		if err != nil {
			return svc, fmt.Errorf("%s %s: %w", c.Name, e.Key, err)
		}
		svc.Environment[e.Key] = escape(v)
	}
	if c.Volume != "" {
		svc.Volumes = []string{volumeName(c) + ":" + c.Volume}
	}
	if c.DockerSocket {
		svc.Volumes = append(svc.Volumes, dockerSocket+":"+dockerSocket)
	}
	routeLabels(svc.Labels, project, sp.Values.Project, c)
	dashboardLabels(svc.Labels, sp, c)
	for _, d := range c.DependsOn {
		if svc.DependsOn == nil {
			svc.DependsOn = map[string]composeDependency{}
		}
		cond := "service_healthy"
		if oneShot[d] {
			cond = "service_completed_successfully"
		}
		svc.DependsOn[d] = composeDependency{Condition: cond}
	}
	return svc, nil
}

// HasOwnerLogin is whether the service's owner login (credentials email and
// password) is created in the service by devstack, rather than the service being
// started with it: n8n and activepieces.
func HasOwnerLogin(name string) bool { return name == "n8n" || name == "activepieces" }

// recordedCredentials are the credentials kept in a service's settings label.
// The password of an owner login is left out: n8n gets only its hash and
// Activepieces is signed up through its API, so the plain password must not
// appear on the container; it is read from devstack.yaml instead.
func recordedCredentials(sp config.Resolved) map[string]string {
	if !HasOwnerLogin(sp.Service.Name) {
		return sp.Values.Cred
	}
	cred := maps.Clone(sp.Values.Cred)
	delete(cred, "password")
	return cred
}

// ownerPasswordSet is whether an owner login's password is not the catalog default.
func ownerPasswordSet(sp config.Resolved) bool {
	if !HasOwnerLogin(sp.Service.Name) {
		return false
	}
	for _, c := range sp.Service.Credentials {
		if c.Name == "password" {
			return sp.Values.Cred["password"] != c.Value
		}
	}
	return false
}

// dockerSocket is the Docker socket, at the same path on the host (or VM) and in containers.
const dockerSocket = "/var/run/docker.sock"

// hostsLabel lists the proxy hostnames of a container's routes, comma
// separated; the proxy is attached to the stack network under these names.
const hostsLabel = "devstack.hosts"

// routeLabels adds the labels that make the shared proxy serve c's routes at
// <sub>.<host project>.localhost and any name under it. Router names carry the
// Compose project so they are unique across projects.
func routeLabels(labels map[string]string, project, hostProject string, c catalog.Container) {
	if len(c.Routes) == 0 {
		return
	}
	labels["traefik.enable"] = "true"
	labels["traefik.docker.network"] = project + "_default"
	var hosts []string
	for _, r := range c.Routes {
		host := catalog.HostName(r.Sub, hostProject)
		hosts = append(hosts, host)
		id := project + "-" + c.Name + "-" + r.Key
		router, service := "traefik.http.routers."+id, "traefik.http.services."+id
		wildcard := fmt.Sprintf("HostRegexp(`^.+\\.%s$`)", regexp.QuoteMeta(host))
		if r.LocalHost {
			// Names under the hostname keep their Host; see catalog.Route.LocalHost.
			labels[router+".rule"] = fmt.Sprintf("Host(`%s`)", host)
			labels[router+".middlewares"] = id + "-localhost"
			labels["traefik.http.middlewares."+id+"-localhost.headers.customrequestheaders.Host"] = "localhost"
			labels["traefik.http.middlewares."+id+"-localhost.headers.customrequestheaders.X-Forwarded-Host"] = ""
			labels[router+"-sub.rule"] = escape(wildcard)
			labels[router+"-sub.entrypoints"] = "web"
			labels[router+"-sub.service"] = id
		} else {
			labels[router+".rule"] = escape(fmt.Sprintf("Host(`%s`) || %s", host, wildcard))
		}
		labels[router+".entrypoints"] = "web"
		labels[router+".service"] = id
		labels[service+".loadbalancer.server.port"] = strconv.Itoa(r.Port)
		if r.H2C {
			labels[service+".loadbalancer.server.scheme"] = "h2c"
		}
	}
	labels[hostsLabel] = strings.Join(hosts, ",")
}

// escape doubles "$" so Compose passes it through instead of interpolating.
func escape(s string) string { return strings.ReplaceAll(s, "$", "$$") }

func escapeAll(ss []string) []string {
	var out []string
	for _, s := range ss {
		out = append(out, escape(s))
	}
	return out
}

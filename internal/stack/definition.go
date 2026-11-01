// Package stack builds and runs the per-project Docker Compose stack.
package stack

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/linkrjr/infrastructure/internal/catalog"
)

// Spec is one service to run with its effective settings: the catalog
// entry, the image version and the ports and credentials after any overrides.
type Spec struct {
	Service catalog.Service
	Version string
	Values  catalog.Values
}

type composeFile struct {
	Name     string                    `json:"name"`
	Services map[string]composeService `json:"services"`
	Volumes  map[string]struct{}       `json:"volumes,omitempty"`
}

type composeService struct {
	Image       string                       `json:"image"`
	Entrypoint  []string                     `json:"entrypoint,omitempty"`
	Ports       []string                     `json:"ports"`
	Environment map[string]string            `json:"environment,omitempty"`
	Volumes     []string                     `json:"volumes,omitempty"`
	Labels      map[string]string            `json:"labels"`
	DependsOn   map[string]composeDependency `json:"depends_on,omitempty"`
	Healthcheck composeHealthcheck           `json:"healthcheck"`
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
func Definition(project string, specs []Spec) ([]byte, error) {
	f := composeFile{Name: project, Services: map[string]composeService{}}
	for _, sp := range specs {
		for _, c := range sp.Service.Containers {
			svc, err := containerService(sp, c)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", sp.Service.Name, err)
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

func volumeName(c catalog.Container) string { return c.Name + "-data" }

func containerService(sp Spec, c catalog.Container) (composeService, error) {
	svc := composeService{
		Image:      c.Ref(sp.Version),
		Entrypoint: escapeAll(c.Entrypoint),
		Labels:     map[string]string{"devstack.service": sp.Service.Name},
		Healthcheck: composeHealthcheck{
			Test:     escapeAll(c.HealthCheck),
			Interval: "2s", Timeout: "5s", Retries: 5,
			// Failed probes do not count while the service boots; T4's timeout decides when to give up.
			StartPeriod: "120s",
		},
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
	for _, d := range c.DependsOn {
		if svc.DependsOn == nil {
			svc.DependsOn = map[string]composeDependency{}
		}
		svc.DependsOn[d] = composeDependency{Condition: "service_healthy"}
	}
	return svc, nil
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

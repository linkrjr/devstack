package stack

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/linkrjr/devstack/internal/catalog"
	"github.com/linkrjr/devstack/internal/config"
	"gopkg.in/yaml.v3"
)

// DashboardURL is where the dashboard is served when the proxy is on port. A
// port of 80 is left out.
func DashboardURL(port int) string {
	url := "http://" + HomeHost
	if port != 80 {
		url += ":" + strconv.Itoa(port)
	}
	return url
}

// dashboardLabels adds the labels that make Homepage list c under its
// project's group: the service's name (the container's when the service runs
// several long-running containers), icon and description, a link to the
// container's first route, and for a container without routes its host
// endpoints. One-shot containers get none, and neither do containers of a
// project with no hostname label. The labels are fixed when the container is
// created, so the link keeps the proxy port it was created with. No
// credentials go on them.
func dashboardLabels(labels map[string]string, sp config.Resolved, c catalog.Container) {
	group := sp.Values.Project
	if c.OneShot || group == "" {
		return
	}
	name, running := sp.Service.Name, 0
	for _, o := range sp.Containers() {
		if !o.OneShot {
			running++
		}
	}
	if running > 1 {
		name = c.Name
	}
	icon := sp.Service.Icon
	if icon == "" {
		icon = catalog.FallbackIcon
	}
	description := sp.Service.Description
	if len(c.Routes) > 0 {
		labels["homepage.href"] = escape(sp.Values.URL[c.Routes[0].Key])
	} else {
		var endpoints []string
		for _, p := range c.Ports {
			endpoints = append(endpoints, fmt.Sprintf("127.0.0.1:%d", sp.Values.Port[p.Name]))
		}
		if len(endpoints) > 0 {
			description += " · " + strings.Join(endpoints, ", ")
		}
	}
	labels[homepageGroupLabel] = group
	labels["homepage.name"] = name
	labels["homepage.icon"] = icon
	labels["homepage.description"] = escape(description)
}

// The dashboard is Homepage, in the shared project, served by the proxy at
// HomeHost. It finds services from the homepage.* labels of devstack's
// containers, through a filter that shows it devstack's containers only.
const (
	homepageContainer = "devstack-home"
	homepageImage     = "ghcr.io/gethomepage/homepage:v2.11.1"
	// homepageGroupLabel names a container's dashboard group: its project.
	homepageGroupLabel = "homepage.group"
	// HomeHost serves the dashboard.
	HomeHost = "home.localhost"

	dockerFilterService   = "docker-filter"
	dockerFilterContainer = "devstack-home-filter"
	dockerFilterImage     = "nginx:1.29-alpine"
	dockerFilterFile      = "docker-filter.conf"
	dockerFilterPort      = 2375
)

// homepageConfigDir is where devstack writes Homepage's config, next to the
// global config. The files in it are devstack's, rewritten on every sync.
func homepageConfigDir() (string, error) {
	path, err := config.GlobalPath()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(path), "homepage"), nil
}

// dockerFilterConf is the nginx config of the Docker filter. Homepage lists
// every container with homepage.* labels, whatever tool created it, and has
// no way to narrow that down; this gives it Docker's container list limited
// to containers with a devstack.service label, and nothing else but the
// inspection of one container, all read-only. A filter Homepage sends of its
// own (by health) is kept next to ours.
func dockerFilterConf() string {
	return `# Written by devstack. Rewritten on every sync: do not edit.
user root;
events {}
http {
  access_log off;
  map $arg_filters $devstack_filters {
    default "%7B%22label%22%3A%5B%22devstack.service%22%5D%7D";
    "~*^%7B(?<rest>.+)%7D$" "%7B%22label%22%3A%5B%22devstack.service%22%5D%2C$rest%7D";
  }
  server {
    listen ` + fmt.Sprint(dockerFilterPort) + `;
    location = /containers/json {
      limit_except GET { deny all; }
      rewrite ^ "/containers/json?all=true&filters=$devstack_filters?" break;
      proxy_pass http://unix:` + dockerSocket + `;
    }
    location ~ ^/containers/[^/]+/json$ {
      limit_except GET { deny all; }
      proxy_pass http://unix:` + dockerSocket + `;
    }
    location / { return 403; }
  }
}
`
}

// homepageSettings is Homepage's settings.yaml: the dashboard's title and one
// row per group, the groups being the projects' dashboard groups.
func homepageSettings(groups []string) ([]byte, error) {
	type row struct {
		Style   string `yaml:"style"`
		Columns int    `yaml:"columns"`
	}
	s := struct {
		Title  string         `yaml:"title"`
		Layout map[string]row `yaml:"layout,omitempty"`
	}{Title: "devstack", Layout: map[string]row{}}
	for _, g := range groups {
		s.Layout[g] = row{Style: "row", Columns: 4}
	}
	return yaml.Marshal(s)
}

// writeHomepageConfig writes Homepage's config files, and the Docker
// filter's, for the dashboard groups there are, and returns their folder.
// A file that already holds its content is left alone so Homepage does not
// reload for nothing.
func writeHomepageConfig(groups []string) (string, error) {
	dir, err := homepageConfigDir()
	if err != nil {
		return "", err
	}
	settings, err := homepageSettings(groups)
	if err != nil {
		return "", err
	}
	docker, err := yaml.Marshal(map[string]any{"devstack": map[string]any{"host": dockerFilterService, "port": dockerFilterPort}})
	if err != nil {
		return "", err
	}
	files := []struct {
		name string
		data []byte
	}{
		{"settings.yaml", settings},
		{"docker.yaml", docker},
		{"services.yaml", nil},
		{"bookmarks.yaml", nil},
		{"widgets.yaml", nil},
		{dockerFilterFile, []byte(dockerFilterConf())},
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("cannot write the Homepage config in %s: %w", dir, err)
	}
	for _, f := range files {
		path := filepath.Join(dir, f.name)
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, f.data) {
			continue
		}
		if err := os.WriteFile(path, f.data, 0o644); err != nil {
			return "", fmt.Errorf("cannot write the Homepage config in %s: %w", dir, err)
		}
	}
	return dir, nil
}

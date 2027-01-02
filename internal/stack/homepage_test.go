package stack

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func sharedFile(t *testing.T, port int) parsedFile {
	t.Helper()
	b, err := sharedDefinition(port, "/cfg/homepage")
	if err != nil {
		t.Fatal(err)
	}
	var f parsedFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestSharedDefinitionRunsHomepageBehindTheProxyWithItsConfigFolder(t *testing.T) {
	svc := sharedFile(t, 80).Services["homepage"]
	if !strings.HasPrefix(svc.Image, "ghcr.io/gethomepage/homepage:v") {
		t.Errorf("image = %q, want a pinned ghcr.io/gethomepage/homepage release", svc.Image)
	}
	if svc.ContainerName != "devstack-home" {
		t.Errorf("container_name = %q", svc.ContainerName)
	}
	if want := []string{"/cfg/homepage:/app/config"}; !slices.Equal(svc.Volumes, want) {
		t.Errorf("volumes = %v, want %v", svc.Volumes, want)
	}
	if len(svc.Ports) != 0 {
		t.Errorf("ports = %v, want none published", svc.Ports)
	}
	want := map[string]string{
		"devstack.service":                                             "home",
		"traefik.enable":                                               "true",
		"traefik.http.routers.devstack-home.rule":                      "Host(`home.localhost`)",
		"traefik.http.routers.devstack-home.entrypoints":               "web",
		"traefik.http.routers.devstack-home.service":                   "devstack-home",
		"traefik.http.services.devstack-home.loadbalancer.server.port": "3000",
	}
	for k, v := range want {
		if svc.Labels[k] != v {
			t.Errorf("label %s = %q, want %q", k, svc.Labels[k], v)
		}
	}
}

func TestSharedDefinitionAllowsTheDashboardHostWithAndWithoutThePort(t *testing.T) {
	for port, want := range map[int]string{80: "home.localhost,home.localhost:80", 8088: "home.localhost,home.localhost:8088"} {
		if got := sharedFile(t, port).Services["homepage"].Environment["HOMEPAGE_ALLOWED_HOSTS"]; got != want {
			t.Errorf("port %d: HOMEPAGE_ALLOWED_HOSTS = %q, want %q", port, got, want)
		}
	}
}

// Homepage lists every container carrying homepage.* labels, so it reaches
// Docker only through a filter that shows it devstack's containers alone.
func TestSharedDefinitionGivesHomepageOnlyAFilteredViewOfDocker(t *testing.T) {
	f := sharedFile(t, 80)
	for _, v := range f.Services["homepage"].Volumes {
		if strings.Contains(v, "docker.sock") {
			t.Errorf("homepage mounts the Docker socket: %v", f.Services["homepage"].Volumes)
		}
	}
	filter := f.Services["docker-filter"]
	want := []string{"/var/run/docker.sock:/var/run/docker.sock:ro", "/cfg/homepage/docker-filter.conf:/etc/nginx/nginx.conf:ro"}
	if !slices.Equal(filter.Volumes, want) {
		t.Errorf("filter volumes = %v, want %v", filter.Volumes, want)
	}
	if len(filter.Ports) != 0 {
		t.Errorf("filter ports = %v, want none published", filter.Ports)
	}
}

func TestDockerFilterConfShowsOnlyDevstackContainersAndRefusesWrites(t *testing.T) {
	conf := dockerFilterConf()
	for _, want := range []string{"devstack.service", "limit_except GET", "return 403", "listen 2375"} {
		if !strings.Contains(conf, want) {
			t.Errorf("conf lacks %q:\n%s", want, conf)
		}
	}
}

func homepageDir(t *testing.T) string {
	t.Helper()
	dir, err := homepageConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestSyncSharedWritesHomepageConfigBeforeStartingIt(t *testing.T) {
	dir := homepageDir(t)
	_ = os.RemoveAll(dir)
	var calls [][]string
	inner := proxyRunner(&calls, "shop\tmailpit.shop.localhost\tshop\nblog\t\tblog\n", "{}")
	var atUp []string
	run := func(ctx context.Context, d string, in io.Reader, stdout, stderr io.Writer, args ...string) error {
		if slices.Contains(args, "up") && slices.Contains(args, "devstack-shared") {
			entries, _ := os.ReadDir(dir)
			for _, e := range entries {
				atUp = append(atUp, e.Name())
			}
		}
		return inner(ctx, d, in, stdout, stderr, args...)
	}
	if err := (Stack{Name: "shop", run: run}).SyncShared(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"settings.yaml", "docker.yaml", "services.yaml", "bookmarks.yaml", "widgets.yaml", "docker-filter.conf"} {
		if !slices.Contains(atUp, name) {
			t.Errorf("%s not written before compose up (found %v)", name, atUp)
		}
	}
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var settings struct {
		Title  string
		Layout map[string]struct {
			Style string
		}
	}
	if err := yaml.Unmarshal(read("settings.yaml"), &settings); err != nil {
		t.Fatal(err)
	}
	if settings.Title != "devstack" || settings.Layout["shop"].Style != "row" || settings.Layout["blog"].Style != "row" {
		t.Errorf("settings = %+v, want title devstack and a row per project group", settings)
	}
	var docker map[string]struct {
		Host string
		Port int
	}
	if err := yaml.Unmarshal(read("docker.yaml"), &docker); err != nil {
		t.Fatal(err)
	}
	if docker["devstack"].Host != "docker-filter" || docker["devstack"].Port != 2375 {
		t.Errorf("docker.yaml = %+v", docker)
	}
	for _, name := range []string{"services.yaml", "bookmarks.yaml", "widgets.yaml"} {
		if len(read(name)) != 0 {
			t.Errorf("%s = %q, want empty", name, read(name))
		}
	}
}

func TestSyncSharedRemovesGroupsOfProjectsThatAreGoneFromTheLayout(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "shop", run: proxyRunner(&calls, "shop\t\tshop\n", "{}")}
	if err := s.SyncShared(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	s = Stack{Name: "shop", run: proxyRunner(&calls, "blog\t\tblog\n", "{}")}
	if err := s.SyncShared(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(homepageDir(t), "settings.yaml"))
	if strings.Contains(string(b), "shop") || !strings.Contains(string(b), "blog") {
		t.Errorf("settings.yaml = %s", b)
	}
}

func TestSyncSharedNamesTheFolderWhenItCannotWriteTheHomepageConfig(t *testing.T) {
	dir := homepageDir(t)
	_ = os.RemoveAll(dir)
	// A file where the folder belongs.
	if err := os.WriteFile(dir, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(dir) })
	var calls [][]string
	err := (Stack{Name: "shop", run: proxyRunner(&calls, "shop\t\tshop\n", "{}")}).SyncShared(context.Background(), 80)
	if err == nil || !strings.Contains(err.Error(), dir) {
		t.Errorf("err = %v, want the folder %s named", err, dir)
	}
	if composeUp(calls, "devstack-shared") {
		t.Errorf("shared project started without its config: %v", calls)
	}
}

func TestSyncSharedWritesNoHomepageConfigWhenNothingNeedsTheSharedProject(t *testing.T) {
	dir := homepageDir(t)
	_ = os.RemoveAll(dir)
	var calls [][]string
	if err := (Stack{Name: "shop", run: proxyRunner(&calls, "", "{}")}).SyncShared(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); err == nil {
		t.Errorf("%s written although the shared project is removed", dir)
	}
}

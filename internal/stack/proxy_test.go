package stack

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/devstack/internal/config"
)

// TestMain keeps the tests away from the user's own ~/.config/devstack.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "devstack-global-")
	if err != nil {
		panic(err)
	}
	config.GlobalPath = func() (string, error) { return filepath.Join(dir, "config.yaml"), nil }
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

func TestProxyLabelIsTheFolderNameAsAHostnameLabel(t *testing.T) {
	for dir, want := range map[string]string{
		"/x/My_App":    "my-app",
		"/x/shop.api":  "shop-api",
		"/x/__":        "project",
		"/x/billing-2": "billing-2",
	} {
		if got := ProxyLabel(dir); got != want {
			t.Errorf("ProxyLabel(%q) = %q, want %q", dir, got, want)
		}
	}
}

func TestDefinitionRoutesHTTPPortsThroughTheProxyInsteadOfPublishingThem(t *testing.T) {
	sp := spec(t, "mailpit")
	sp.Expose("shop", 80)
	svc := definition(t, "devstack-shop-abc", sp).Services["mailpit"]
	want := map[string]string{
		"traefik.enable":         "true",
		"traefik.docker.network": "devstack-shop-abc_default",
		"traefik.http.routers.devstack-shop-abc-mailpit-ui.rule":                      "Host(`mailpit.shop.localhost`) || HostRegexp(`^.+\\.mailpit\\.shop\\.localhost$$`)",
		"traefik.http.routers.devstack-shop-abc-mailpit-ui.entrypoints":               "web",
		"traefik.http.routers.devstack-shop-abc-mailpit-ui.service":                   "devstack-shop-abc-mailpit-ui",
		"traefik.http.services.devstack-shop-abc-mailpit-ui.loadbalancer.server.port": "8025",
		hostsLabel: "mailpit.shop.localhost",
	}
	for k, v := range want {
		if svc.Labels[k] != v {
			t.Errorf("label %s = %q, want %q", k, svc.Labels[k], v)
		}
	}
	if !reflect.DeepEqual(svc.Ports, []string{"127.0.0.1:1025:1025"}) {
		t.Errorf("ports = %v, want only smtp", svc.Ports)
	}
}

func flociSpec(t *testing.T, cloud string, multi bool) config.Resolved {
	t.Helper()
	sp := spec(t, "floci")
	sp.SetFloci(cloud, nil, multi)
	sp.Expose("shop", 80)
	return sp
}

func TestDefinitionRunsEachFlociRegionWithItsOwnVolumeAndTheDockerSocket(t *testing.T) {
	f := definition(t, "p", flociSpec(t, "aws", true))
	for _, region := range []string{"us-east-1", "eu-west-1"} {
		svc, ok := f.Services["floci-"+region]
		if !ok {
			t.Fatalf("no floci-%s service in %v", region, f.Services)
		}
		want := []string{"floci-aws-" + region + "-data:/app/data", "/var/run/docker.sock:/var/run/docker.sock"}
		if !reflect.DeepEqual(svc.Volumes, want) {
			t.Errorf("%s volumes = %v, want %v", region, svc.Volumes, want)
		}
		if svc.Image != "floci/floci:2.4.0" || svc.Environment["FLOCI_DEFAULT_REGION"] != region {
			t.Errorf("%s: image %s, env %v", region, svc.Image, svc.Environment)
		}
		if _, ok := f.Volumes["floci-aws-"+region+"-data"]; !ok {
			t.Errorf("volume for %s not declared", region)
		}
	}
	var st Settings
	if err := json.Unmarshal([]byte(strings.ReplaceAll(f.Services["floci-us-east-1"].Labels[settingsLabel], "$$", "$")), &st); err != nil {
		t.Fatal(err)
	}
	if st.Cloud != "aws" || !st.MultiRegion || !reflect.DeepEqual(st.Regions, []string{"us-east-1", "eu-west-1"}) {
		t.Errorf("settings = %+v", st)
	}
}

func TestDefinitionSendsPathStyleAWSRequestsToFlociAsPlainLocalhost(t *testing.T) {
	labels := definition(t, "p", flociSpec(t, "aws", false)).Services["floci"].Labels
	router := "traefik.http.routers.p-floci-floci"
	want := map[string]string{
		router + ".rule":        "Host(`floci.shop.localhost`)",
		router + ".middlewares": "p-floci-floci-localhost",
		"traefik.http.middlewares.p-floci-floci-localhost.headers.customrequestheaders.Host":             "localhost",
		"traefik.http.middlewares.p-floci-floci-localhost.headers.customrequestheaders.X-Forwarded-Host": "",
		router + "-sub.rule":    "HostRegexp(`^.+\\.floci\\.shop\\.localhost$$`)",
		router + "-sub.service": "p-floci-floci",
	}
	for k, v := range want {
		if got, ok := labels[k]; !ok || got != v {
			t.Errorf("label %s = %q, want %q", k, got, v)
		}
	}
}

func TestDefinitionTalksHTTP2ToGCPFloci(t *testing.T) {
	labels := definition(t, "p", flociSpec(t, "gcp", false)).Services["floci"].Labels
	if got := labels["traefik.http.services.p-floci-floci.loadbalancer.server.scheme"]; got != "h2c" {
		t.Errorf("scheme = %q, want h2c", got)
	}
}

func TestProxyDefinitionPublishesOnBothLoopbacksAndServesTheDashboard(t *testing.T) {
	b, err := sharedDefinition(8088, "/cfg")
	if err != nil {
		t.Fatal(err)
	}
	var f parsedFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	svc := f.Services["traefik"]
	if want := []string{"127.0.0.1:8088:80", "[::1]:8088:80"}; !reflect.DeepEqual(svc.Ports, want) {
		t.Errorf("ports = %v, want %v", svc.Ports, want)
	}
	if svc.Labels["traefik.http.routers.devstack-dashboard.rule"] != "Host(`traefik.localhost`)" || svc.Labels[proxyPortLabel] != "8088" {
		t.Errorf("labels = %v", svc.Labels)
	}
	if !reflect.DeepEqual(svc.Volumes, []string{"/var/run/docker.sock:/var/run/docker.sock:ro"}) {
		t.Errorf("volumes = %v", svc.Volumes)
	}
}

func TestProxyDefinitionMapsHostDockerInternalToTheHostGateway(t *testing.T) {
	b, err := sharedDefinition(80, "/cfg")
	if err != nil {
		t.Fatal(err)
	}
	var f parsedFile
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if want := []string{"host.docker.internal:host-gateway"}; !reflect.DeepEqual(f.Services["traefik"].ExtraHosts, want) {
		t.Errorf("extra_hosts = %v, want %v", f.Services["traefik"].ExtraHosts, want)
	}
}

// proxyRunner answers `docker ps` with ps and `docker inspect` of the proxy
// with networks, recording every call.
func proxyRunner(calls *[][]string, ps, networks string) runner {
	return func(_ context.Context, _ string, _ io.Reader, stdout, _ io.Writer, args ...string) error {
		*calls = append(*calls, args)
		switch {
		case args[0] == "ps":
			_, _ = io.WriteString(stdout, ps)
		case args[0] == "inspect" && slices.Contains(args, "{{json .NetworkSettings.Networks}}"):
			_, _ = io.WriteString(stdout, networks)
		}
		return nil
	}
}

func hasCall(calls [][]string, want ...string) bool {
	return slices.ContainsFunc(calls, func(c []string) bool { return reflect.DeepEqual(c, want) })
}

func TestSyncSharedAttachesItToEachRoutedProjectUnderItsHostnames(t *testing.T) {
	var calls [][]string
	ps := "shop\tmailpit.shop.localhost\nshop\tfloci.shop.localhost\nblog\tvault.blog.localhost\n"
	networks := `{"devstack-shared_default":{"Aliases":["traefik"]},"blog_default":{"Aliases":["vault.blog.localhost"]},"gone_default":{"Aliases":["x.gone.localhost"]}}`
	s := Stack{Name: "shop", run: proxyRunner(&calls, ps, networks)}
	if err := s.SyncShared(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(calls, func(c []string) bool {
		return slices.Equal(c[:3], []string{"compose", "-p", "devstack-shared"}) && slices.Contains(c, "up")
	}) {
		t.Errorf("proxy not started: %v", calls)
	}
	if !hasCall(calls, "network", "connect", "--alias", "mailpit.shop.localhost", "--alias", "floci.shop.localhost", "shop_default", "devstack-proxy") {
		t.Errorf("not attached to shop_default: %v", calls)
	}
	if !hasCall(calls, "network", "disconnect", "--force", "gone_default", "devstack-proxy") {
		t.Errorf("not detached from a project that is gone: %v", calls)
	}
	for _, c := range calls {
		if slices.Contains(c, "blog_default") {
			t.Errorf("blog_default already has its aliases but was touched: %v", c)
		}
	}
}

func TestSyncSharedReattachesAProjectWhoseHostnamesChanged(t *testing.T) {
	var calls [][]string
	networks := `{"shop_default":{"Aliases":["mailpit.shop.localhost"]}}`
	s := Stack{Name: "shop", run: proxyRunner(&calls, "shop\tmailpit.shop.localhost,vault.shop.localhost\n", networks)}
	if err := s.SyncShared(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	if !hasCall(calls, "network", "disconnect", "--force", "shop_default", "devstack-proxy") ||
		!hasCall(calls, "network", "connect", "--alias", "mailpit.shop.localhost", "--alias", "vault.shop.localhost", "shop_default", "devstack-proxy") {
		t.Errorf("calls = %v", calls)
	}
}

func TestSyncSharedRemovesTheProxyWhenNoProjectNeedsIt(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "shop", run: proxyRunner(&calls, "", "{}")}
	if err := s.SyncShared(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	if !hasCall(calls, "compose", "-p", "devstack-shared", "down") {
		t.Errorf("calls = %v", calls)
	}
}

func TestSharedDefinitionIsTheDevstackSharedProject(t *testing.T) {
	b, err := sharedDefinition(80, "/cfg")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Name     string
		Services map[string]struct {
			ContainerName string `json:"container_name"`
		}
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	if f.Name != "devstack-shared" || f.Services["traefik"].ContainerName != "devstack-proxy" {
		t.Errorf("project %q, traefik container %q", f.Name, f.Services["traefik"].ContainerName)
	}
}

func TestSyncSharedStartsTheSharedProjectForAStackWithoutHostnames(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "db", run: proxyRunner(&calls, "db\t\n", "{}")}
	if err := s.SyncShared(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	if !composeUp(calls, "devstack-shared") || composeDown(calls, "devstack-shared") {
		t.Errorf("calls = %v, want the shared project started", calls)
	}
	for _, c := range calls {
		if slices.Contains(c, "connect") {
			t.Errorf("attached to a project without routes: %v", c)
		}
	}
}

func TestSyncSharedKeepsTheSharedProjectWhileAnotherProjectHasContainers(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "shop", run: proxyRunner(&calls, "blog\t\n", "{}")}
	if err := s.SyncShared(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	if composeDown(calls, "devstack-shared") || !composeUp(calls, "devstack-shared") {
		t.Errorf("calls = %v, want the shared project kept", calls)
	}
}

func TestSyncSharedDoesNotCountItsOwnContainersAsNeedingIt(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "shop", run: proxyRunner(&calls, "devstack-shared\t\ndevstack-shared\t\n", "{}")}
	if err := s.SyncShared(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	if !composeDown(calls, "devstack-shared") {
		t.Errorf("calls = %v, want the shared project removed", calls)
	}
}

// withOldProxy answers `docker compose ls` with the listed Compose projects.
func withOldProxy(calls *[][]string, run runner, projects ...string) runner {
	list := []map[string]string{}
	for _, p := range projects {
		list = append(list, map[string]string{"Name": p, "Status": "running(1)"})
	}
	b, _ := json.Marshal(list)
	return func(ctx context.Context, dir string, in io.Reader, stdout, stderr io.Writer, args ...string) error {
		if len(args) > 1 && args[0] == "compose" && args[1] == "ls" {
			*calls = append(*calls, args)
			_, err := stdout.Write(b)
			return err
		}
		return run(ctx, dir, in, stdout, stderr, args...)
	}
}

func composeLsCalls(calls [][]string) int {
	n := 0
	for _, c := range calls {
		if len(c) > 1 && c[0] == "compose" && c[1] == "ls" {
			n++
		}
	}
	return n
}

func TestSyncSharedRemovesAnOldDevstackProxyProjectBeforeStartingTheSharedOne(t *testing.T) {
	var calls [][]string
	run := withOldProxy(&calls, proxyRunner(&calls, "shop\tmailpit.shop.localhost\n", "{}"), "other", "devstack-proxy")
	if err := (Stack{Name: "shop", run: run}).SyncShared(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	old := slices.IndexFunc(calls, func(c []string) bool { return slices.Equal(c, []string{"compose", "-p", "devstack-proxy", "down"}) })
	up := slices.IndexFunc(calls, func(c []string) bool {
		return slices.Equal(c[:3], []string{"compose", "-p", "devstack-shared"}) && slices.Contains(c, "up")
	})
	if old < 0 || up < 0 || old > up {
		t.Errorf("calls = %v, want the old project removed before the shared one starts", calls)
	}
}

func TestSyncSharedMigrationCostsOneListingAndNothingElseWhenThereIsNoOldProject(t *testing.T) {
	var calls [][]string
	run := withOldProxy(&calls, proxyRunner(&calls, "shop\tmailpit.shop.localhost\n", "{}"), "other")
	if err := (Stack{Name: "shop", run: run}).SyncShared(context.Background(), 80); err != nil {
		t.Fatal(err)
	}
	if n := composeLsCalls(calls); n != 1 {
		t.Errorf("compose ls ran %d times, want 1", n)
	}
	if composeDown(calls, "devstack-proxy") {
		t.Errorf("calls = %v, want no migration", calls)
	}
}

func TestSyncSharedFailsNamingTheOldProjectWhenItCannotRemoveIt(t *testing.T) {
	var calls [][]string
	inner := withOldProxy(&calls, proxyRunner(&calls, "shop\tmailpit.shop.localhost\n", "{}"), "devstack-proxy")
	run := func(ctx context.Context, dir string, in io.Reader, stdout, stderr io.Writer, args ...string) error {
		if slices.Contains(args, "devstack-proxy") && slices.Contains(args, "down") {
			_, _ = io.WriteString(stdout, "boom")
			return io.ErrUnexpectedEOF
		}
		return inner(ctx, dir, in, stdout, stderr, args...)
	}
	err := (Stack{Name: "shop", run: run}).SyncShared(context.Background(), 80)
	if err == nil || !strings.Contains(err.Error(), "devstack-proxy") || !strings.Contains(err.Error(), "docker compose -p devstack-proxy down") {
		t.Errorf("err = %v", err)
	}
	if composeUp(calls, "devstack-shared") {
		t.Errorf("shared project started despite the failed migration: %v", calls)
	}
}

func TestUpChecksTheProxyPortForAStackWithoutHostnames(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{nil}}
	_, err := upWithBusy(t, f, time.Second, busy(80), resolved(t, "postgres", nil))
	if err == nil || !strings.Contains(err.Error(), "port 80 is already in use but the devstack proxy needs it") {
		t.Errorf("err = %v, want the proxy port error", err)
	}
	if f.upCalls() != 0 {
		t.Errorf("compose up ran despite the busy proxy port")
	}
}

func TestCheckHostClashRejectsAHostnameAnotherProjectServes(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "devstack-shop-111", Host: "shop", run: proxyRunner(&calls, "devstack-shop-222\tmailpit.shop.localhost\n", "")}
	err := s.checkHostClash(context.Background(), []config.Resolved{spec(t, "mailpit")})
	if err == nil || !strings.Contains(err.Error(), "mailpit.shop.localhost") || !strings.Contains(err.Error(), "devstack-shop-222") {
		t.Errorf("err = %v", err)
	}
	s.run = proxyRunner(&calls, "devstack-shop-111\tmailpit.shop.localhost\n", "")
	if err := s.checkHostClash(context.Background(), []config.Resolved{spec(t, "mailpit")}); err != nil {
		t.Errorf("our own hostnames reported as a clash: %v", err)
	}
}

func TestCheckProxyPortAcceptsThePortTheProxyAlreadyHas(t *testing.T) {
	running := func(_ context.Context, _ string, _ io.Reader, stdout, _ io.Writer, _ ...string) error {
		_, err := io.WriteString(stdout, "true 80\n")
		return err
	}
	if err := (Stack{run: running}).checkProxyPort(context.Background(), 80, busy(80)); err != nil {
		t.Errorf("err = %v", err)
	}
	err := (Stack{run: running}).checkProxyPort(context.Background(), 8080, busy(8080))
	if err == nil || !strings.Contains(err.Error(), "8080") || !strings.Contains(err.Error(), "config.yaml") {
		t.Errorf("err = %v, want the busy port and the global config named", err)
	}
}

func TestDownDetachesTheProxyBeforeRemovingTheNetwork(t *testing.T) {
	var calls [][]string
	s := Stack{Name: "p", run: downRunner(&calls, "abc\n")}
	if err := s.Down(context.Background(), false, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	detach := slices.IndexFunc(calls, func(c []string) bool {
		return reflect.DeepEqual(c, []string{"network", "disconnect", "--force", "p_default", "devstack-proxy"})
	})
	down := slices.IndexFunc(calls, func(c []string) bool { return reflect.DeepEqual(c, []string{"compose", "-p", "p", "down"}) })
	if detach < 0 || down < 0 || detach > down {
		t.Errorf("calls = %v, want the proxy detached before compose down", calls)
	}
}

func TestUpFailsWhenAnotherSameNamedFolderServesTheHostnames(t *testing.T) {
	f := &fakeDocker{snapshots: [][]Container{{}}}
	run := func(ctx context.Context, dir string, stdin io.Reader, stdout, stderr io.Writer, args ...string) error {
		if args[0] == "ps" {
			_, err := io.WriteString(stdout, "devstack-other\tmailpit.p.localhost\n")
			return err
		}
		return f.run(ctx, dir, stdin, stdout, stderr, args...)
	}
	sp := spec(t, "mailpit")
	sp.Expose("p", 80)
	err := Stack{Name: "p", Host: "p", run: run}.Up(context.Background(), []config.Resolved{sp}, time.Second, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "already served") || f.upCalls() != 0 {
		t.Errorf("err = %v, up calls = %d", err, f.upCalls())
	}
}

package swarm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// simLima fakes limactl well enough for Create: it remembers the VMs that
// were created and started, the templates they were created from, and which
// nodes joined the swarm.
type simLima struct {
	existing  []string          // VMs present before create
	vms       map[string]string // name -> status
	order     []string
	templates map[string]string
	calls     []string
	joined    map[string]bool
	failOn    string // a call prefix that fails
	notReady  map[string]bool
	healAfter int // node ls calls after which every node turns Ready; 0 = never
	lsCalls   int
	stale     map[string]bool   // deleted VMs whose node entry is still listed Down
	ghost     map[string]bool   // deleted VMs whose node entry is still listed Ready
	failRm    string            // node whose `node rm` fails
	failDem   bool              // `node demote` fails
	stdins    map[string]string // call -> what was piped to its stdin
	swarmIDs  map[string]string // node name -> Swarm node ID, as `node ls` shows them
	// containers is the state ("running", "exited") of each container a docker
	// run started, by node and then container name.
	containers map[string]map[string]string
	// volumes holds the data volumes a docker run created, by node.
	volumes map[string]map[string]bool
}

func newSim(existing ...string) *simLima {
	s := &simLima{vms: map[string]string{}, templates: map[string]string{}, joined: map[string]bool{}, stale: map[string]bool{}, ghost: map[string]bool{}, notReady: map[string]bool{}}
	for _, n := range existing {
		s.vms[n] = "Running"
		s.order = append(s.order, n)
	}
	return s
}

// runStdin is run for a call that also pipes stdin; it keeps what was piped.
func (s *simLima) runStdin(ctx context.Context, stdin io.Reader, args ...string) (string, error) {
	data, err := io.ReadAll(stdin)
	if err != nil {
		return "", err
	}
	if s.stdins == nil {
		s.stdins = map[string]string{}
	}
	s.stdins[strings.Join(args, " ")] = string(data)
	return s.run(ctx, args...)
}

func (s *simLima) run(_ context.Context, args ...string) (string, error) {
	key := strings.Join(args, " ")
	s.calls = append(s.calls, key)
	if s.failOn != "" && strings.HasPrefix(key, s.failOn) {
		return "", errors.New("exit status 1: boom")
	}
	switch args[0] {
	case "list":
		var b strings.Builder
		for _, n := range s.order {
			fmt.Fprintf(&b, `{"name":%q,"status":%q,"cpus":2,"memory":%d,"dir":"/lima/%s"}`+"\n", n, s.vms[n], 2<<30, n)
		}
		return b.String(), nil
	case "create":
		name := strings.TrimPrefix(args[1], "--name=")
		data, err := os.ReadFile(args[len(args)-1])
		if err != nil {
			return "", err
		}
		s.templates[name] = string(data)
		s.vms[name] = "Stopped"
		s.order = append(s.order, name)
	case "start":
		s.vms[args[len(args)-1]] = "Running"
	case "shell":
		name := args[1]
		rest := strings.Join(args[2:], " ")
		switch {
		case strings.Contains(rest, "ip -4"):
			return "1.1.1.1 via 192.168.104.2 dev eth0 src 192.168.104.7 uid 501 \n    cache \n", nil
		case strings.Contains(rest, "swarm init"):
			s.joined[name] = true
		case strings.Contains(rest, "join-token -q manager"):
			return "MGRTOKEN\n", nil
		case strings.Contains(rest, "join-token -q worker"):
			return "WRKTOKEN\n", nil
		case strings.Contains(rest, "swarm join"):
			s.joined[name] = true
		case strings.Contains(rest, "node ls --format {{.ID}} {{.Hostname}}"):
			var b strings.Builder
			for n, id := range s.swarmIDs {
				fmt.Fprintf(&b, "%s %s\n", id, n)
			}
			return b.String(), nil
		case strings.Contains(rest, "node ls"):
			s.lsCalls++
			var b strings.Builder
			for _, n := range s.order {
				if s.joined[n] {
					st := "Ready"
					if s.notReady[n] && (s.healAfter == 0 || s.lsCalls <= s.healAfter) {
						st = "Down"
					}
					fmt.Fprintf(&b, "%s %s\n", n, st)
				}
			}
			for n := range s.stale {
				fmt.Fprintf(&b, "%s Down\n", n)
			}
			for n := range s.ghost {
				fmt.Fprintf(&b, "%s Ready\n", n)
			}
			return b.String(), nil
		case strings.Contains(rest, "docker ps -a --filter name=^"):
			name := strings.TrimSuffix(strings.TrimPrefix(rest[strings.Index(rest, "name=^"):], "name=^"), "$ --format {{.State}}")
			return s.containers[shellNode(args)][name], nil
		case strings.Contains(rest, "docker volume ls -q --filter name=^"):
			name := strings.TrimSuffix(strings.TrimPrefix(rest[strings.Index(rest, "name=^"):], "name=^"), "$")
			if s.volumes[shellNode(args)][name] {
				return name + "\n", nil
			}
		case strings.HasPrefix(rest, "sudo docker volume rm -f "):
			delete(s.volumes[shellNode(args)], strings.TrimPrefix(rest, "sudo docker volume rm -f "))
		case strings.Contains(rest, "sudo docker run"):
			s.setContainer(shellNode(args), rest[strings.Index(rest, "--name ")+len("--name "):], "running")
			for _, vol := range []string{arcaneDataVol, arcaneAgentDataVol} {
				if strings.Contains(rest, " "+vol+":") {
					s.setVolume(shellNode(args), vol)
				}
			}
		case strings.HasPrefix(rest, "sudo docker start "):
			s.setContainer(shellNode(args), strings.TrimPrefix(rest, "sudo docker start "), "running")
		case strings.HasPrefix(rest, "sudo docker rm -f "):
			delete(s.containers[shellNode(args)], strings.TrimPrefix(rest, "sudo docker rm -f "))
		case strings.Contains(rest, "node demote"):
			if s.failDem {
				return "", errors.New("exit status 1: demote refused")
			}
		case strings.Contains(rest, "node rm --force "):
			n := strings.TrimSpace(rest[strings.Index(rest, "node rm --force ")+len("node rm --force "):])
			if n == s.failRm {
				return "", errors.New("exit status 1: rm refused")
			}
			delete(s.stale, n)
			delete(s.ghost, n)
		case strings.Contains(rest, "swarm leave"):
			s.joined[name] = false
		}
	}
	return "", nil
}

func shellNode(args []string) string { return args[1] }

// setContainer records the state of a container; name may be followed by more
// docker run arguments.
func (s *simLima) setContainer(node, name, state string) {
	name = strings.Fields(name)[0]
	if s.containers == nil {
		s.containers = map[string]map[string]string{}
	}
	if s.containers[node] == nil {
		s.containers[node] = map[string]string{}
	}
	s.containers[node][name] = state
}

func (s *simLima) setVolume(node, name string) {
	if s.volumes == nil {
		s.volumes = map[string]map[string]bool{}
	}
	if s.volumes[node] == nil {
		s.volumes[node] = map[string]bool{}
	}
	s.volumes[node][name] = true
}

// deleteVM removes a VM by hand: its node entry stays behind as Down.
func (s *simLima) deleteVM(name string) {
	delete(s.vms, name)
	delete(s.containers, name)
	delete(s.volumes, name)
	for i, n := range s.order {
		if n == name {
			s.order = append(s.order[:i], s.order[i+1:]...)
			break
		}
	}
	if s.joined[name] {
		s.joined[name] = false
		s.stale[name] = true
	}
}

// healthyCluster is a finished managers+workers cluster: every VM running and
// joined, with the node counts recorded.
func healthyCluster(t *testing.T, managers, workers int) (*simLima, *Cluster) {
	t.Helper()
	lima := newSim()
	for _, n := range nodesOf(Shape{managers, workers}) {
		lima.vms[n.name] = "Running"
		lima.order = append(lima.order, n.name)
		lima.joined[n.name] = true
	}
	c := createCluster(t, lima, &fake{})
	if err := c.recordShape(managers, workers); err != nil {
		t.Fatal(err)
	}
	return lima, c
}

// changed reports whether any call changed a VM or the swarm.
func (s *simLima) changed() bool {
	for _, p := range []string{"create", "start", "delete", "stop", "shell devstack-swarm-manager-1 sudo docker swarm", "shell devstack-swarm-worker"} {
		if s.called(p) {
			return true
		}
	}
	return false
}

func (s *simLima) called(prefix string) bool {
	for _, c := range s.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

func (s *simLima) index(prefix string) int {
	for i, c := range s.calls {
		if strings.HasPrefix(c, prefix) {
			return i
		}
	}
	return -1
}

func createCluster(t *testing.T, lima *simLima, docker *fake) *Cluster {
	t.Helper()
	dir := t.TempDir()
	return &Cluster{Lima: lima.run, LimaStdin: lima.runStdin, Docker: docker.run, ShapePath: filepath.Join(dir, "swarm.json"), ArcanePath: filepath.Join(dir, "arcane.json"),
		Probe: func(context.Context, string) error { return nil }, Arcane: &fakeArcane{lima: lima}, PollEvery: time.Millisecond}
}

func defaults() Options {
	return Options{Managers: 1, Workers: 2, CPUs: 2, Memory: "2GiB", Disk: "20GiB", Timeout: time.Minute}
}

func TestValidateAcceptsTheDefaults(t *testing.T) {
	if err := defaults().Validate(); err != nil {
		t.Error(err)
	}
}

func TestValidateRejectsEachBadFlagNamingTheFlagAndItsAllowedValues(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*Options)
		want   []string
	}{
		{"managers 2", func(o *Options) { o.Managers = 2 }, []string{"--managers", "1, 3 or 5"}},
		{"managers 0", func(o *Options) { o.Managers = 0 }, []string{"--managers", "1, 3 or 5"}},
		{"workers 6", func(o *Options) { o.Workers = 6 }, []string{"--workers", "0 to 5"}},
		{"workers -1", func(o *Options) { o.Workers = -1 }, []string{"--workers", "0 to 5"}},
		{"cpus 0", func(o *Options) { o.CPUs = 0 }, []string{"--cpus", "at least 1"}},
		{"memory 512MiB", func(o *Options) { o.Memory = "512MiB" }, []string{"--memory", "at least 1GiB"}},
		{"memory junk", func(o *Options) { o.Memory = "lots" }, []string{"--memory", "2GiB"}},
		{"disk 5GiB", func(o *Options) { o.Disk = "5GiB" }, []string{"--disk", "at least 10GiB"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := defaults()
			tc.mutate(&o)
			err := o.Validate()
			if err == nil {
				t.Fatal("no error")
			}
			for _, w := range tc.want {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("err %q lacks %q", err, w)
				}
			}
		})
	}
}

func TestValidateAcceptsTheBoundaryValues(t *testing.T) {
	for _, m := range []int{1, 3, 5} {
		o := defaults()
		o.Managers = m
		if err := o.Validate(); err != nil {
			t.Errorf("managers %d: %v", m, err)
		}
	}
	o := Options{Managers: 1, Workers: 0, CPUs: 1, Memory: "1024MiB", Disk: "10GiB"}
	if err := o.Validate(); err != nil {
		t.Error(err)
	}
}

func TestCreateWithInvalidOptionsCreatesNoVM(t *testing.T) {
	lima := newSim()
	o := defaults()
	o.Managers = 2
	if err := createCluster(t, lima, &fake{}).Create(context.Background(), o, &strings.Builder{}); err == nil {
		t.Fatal("no error")
	}
	if len(lima.calls) != 0 {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateIgnoresVMsThatAreNotSwarmNodes(t *testing.T) {
	lima := newSim("default")
	if err := createCluster(t, lima, &fake{}).Create(context.Background(), defaults(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
}

func TestCreateBuildsTheDefaultThreeNodeClusterInOrder(t *testing.T) {
	lima := newSim()
	if err := createCluster(t, lima, &fake{}).Create(context.Background(), defaults(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	want := []string{"devstack-swarm-manager-1", "devstack-swarm-worker-1", "devstack-swarm-worker-2"}
	if fmt.Sprint(lima.order) != fmt.Sprint(want) {
		t.Errorf("VMs = %v", lima.order)
	}
	for _, n := range want {
		if lima.vms[n] != "Running" || !lima.joined[n] {
			t.Errorf("%s status=%s joined=%v", n, lima.vms[n], lima.joined[n])
		}
	}
}

func TestCreateWithThreeManagersAndNoWorkersJoinsTheOthersAsManagers(t *testing.T) {
	lima := newSim()
	o := defaults()
	o.Managers, o.Workers = 3, 0
	if err := createCluster(t, lima, &fake{}).Create(context.Background(), o, &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if len(lima.order) != 3 || !lima.called("shell devstack-swarm-manager-3 sudo docker swarm join --token MGRTOKEN 192.168.104.7:2377") {
		t.Errorf("order=%v calls=%v", lima.order, lima.calls)
	}
}

func TestCreateInitialisesTheSwarmOnTheFirstManagerWithItsUserV2Address(t *testing.T) {
	lima := newSim()
	if err := createCluster(t, lima, &fake{}).Create(context.Background(), defaults(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if !lima.called("shell devstack-swarm-manager-1 sudo docker swarm init --advertise-addr 192.168.104.7") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateJoinsWorkersAsWorkersWithTheWorkerToken(t *testing.T) {
	lima := newSim()
	if err := createCluster(t, lima, &fake{}).Create(context.Background(), defaults(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if !lima.called("shell devstack-swarm-worker-2 sudo docker swarm join --token WRKTOKEN 192.168.104.7:2377") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateRecordsTheNodeCountsBeforeCreatingAnyVM(t *testing.T) {
	lima := newSim()
	c := createCluster(t, lima, &fake{})
	lima.failOn = "create"
	_ = c.Create(context.Background(), defaults(), &strings.Builder{})
	s, ok, _ := c.loadShape()
	if !ok || s != (Shape{1, 2}) {
		t.Errorf("shape = %+v ok=%v", s, ok)
	}
}

func TestCreateMakesTheContextPointAtTheFirstManagerSocketWithoutSwitchingToIt(t *testing.T) {
	lima, docker := newSim(), &fake{}
	if err := createCluster(t, lima, docker).Create(context.Background(), defaults(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if !docker.called("context create devstack-swarm --docker host=unix:///lima/devstack-swarm-manager-1/sock/docker.sock") {
		t.Errorf("docker calls = %v", docker.calls)
	}
	if docker.called("context use") {
		t.Errorf("switched context: %v", docker.calls)
	}
}

func TestCreateReplacesAnExistingContext(t *testing.T) {
	docker := &fake{out: map[string]string{"context ls --quiet": "default\ndevstack-swarm\n"}}
	if err := createCluster(t, newSim(), docker).Create(context.Background(), defaults(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if !docker.called("context rm --force devstack-swarm") {
		t.Errorf("docker calls = %v", docker.calls)
	}
}

func TestCreateTemplateForwardsPortsOnlyOnTheFirstManager(t *testing.T) {
	lima := newSim()
	if err := createCluster(t, lima, &fake{}).Create(context.Background(), defaults(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	m1 := lima.templates["devstack-swarm-manager-1"]
	if !strings.Contains(m1, "hostSocket") || strings.Contains(m1, "ignore: true") {
		t.Errorf("manager-1 template:\n%s", m1)
	}
	w1 := lima.templates["devstack-swarm-worker-1"]
	if !strings.Contains(w1, "ignore: true") || strings.Contains(w1, "hostSocket") {
		t.Errorf("worker-1 template:\n%s", w1)
	}
}

func TestTemplateUsesUserV2NetworkSizesPinnedDockerAndTheNodeHostname(t *testing.T) {
	o := defaults()
	o.CPUs, o.Memory, o.Disk = 3, "4GiB", "30GiB"
	got := template("devstack-swarm-worker-1", o, false)
	for _, want := range []string{"cpus: 3", `memory: "4GiB"`, `disk: "30GiB"`, "user-v2", "template:_images/ubuntu-24.04", "VERSION=" + DockerVersion, "set-hostname devstack-swarm-worker-1", "vmType: vz", "script: |\n    #!/bin/bash"} {
		if !strings.Contains(got, want) {
			t.Errorf("template lacks %q:\n%s", want, got)
		}
	}
}

func TestCreateReportsOneProgressLinePerStepAndNode(t *testing.T) {
	var out strings.Builder
	if err := createCluster(t, newSim(), &fake{}).Create(context.Background(), defaults(), &out); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"creating devstack-swarm-manager-1", "creating devstack-swarm-worker-1", "joined devstack-swarm-worker-1 as worker", "docker --context devstack-swarm node ls", "127.0.0.1"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestCreatePrintsTheStatusTableAtTheEnd(t *testing.T) {
	var out strings.Builder
	if err := createCluster(t, newSim(), &fake{}).Create(context.Background(), defaults(), &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "NAME") || !strings.Contains(out.String(), "context: devstack-swarm") {
		t.Errorf("output:\n%s", out.String())
	}
}

func TestCreateErrorNamesTheNodeAndTheLimactlMessage(t *testing.T) {
	lima := newSim()
	lima.failOn = "start --tty=false devstack-swarm-worker-1"
	err := createCluster(t, lima, &fake{}).Create(context.Background(), defaults(), &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "devstack-swarm-worker-1") || !strings.Contains(err.Error(), "boom") {
		t.Errorf("err = %v", err)
	}
}

func TestCreateLeavesVMsAsTheyAreWhenAStepFails(t *testing.T) {
	lima := newSim()
	lima.failOn = "start --tty=false devstack-swarm-worker-1"
	_ = createCluster(t, lima, &fake{}).Create(context.Background(), defaults(), &strings.Builder{})
	if lima.called("delete") || lima.called("stop") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateFailsNamingNodesNotReadyWithinTheTimeout(t *testing.T) {
	lima := newSim()
	lima.notReady["devstack-swarm-worker-2"] = true
	o := defaults()
	o.Timeout = 20 * time.Millisecond
	err := createCluster(t, lima, &fake{}).Create(context.Background(), o, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "devstack-swarm-worker-2") || !strings.Contains(err.Error(), "devstack swarm status") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "devstack-swarm-worker-1") {
		t.Errorf("names a ready node: %v", err)
	}
	if lima.called("delete") {
		t.Error("deleted VMs")
	}
}

func TestWaitReadyReturnsOnceEveryExpectedNodeIsReady(t *testing.T) {
	lima := newSim("devstack-swarm-manager-1", "devstack-swarm-worker-1")
	lima.joined["devstack-swarm-manager-1"], lima.joined["devstack-swarm-worker-1"] = true, true
	c := createCluster(t, lima, &fake{})
	if err := c.recordShape(1, 1); err != nil {
		t.Fatal(err)
	}
	if err := c.WaitReady(context.Background(), time.Second); err != nil {
		t.Error(err)
	}
}

func TestWaitReadyNamesNodesThatNeverJoined(t *testing.T) {
	lima := newSim("devstack-swarm-manager-1", "devstack-swarm-worker-1")
	lima.joined["devstack-swarm-manager-1"] = true
	c := createCluster(t, lima, &fake{})
	if err := c.recordShape(1, 1); err != nil {
		t.Fatal(err)
	}
	err := c.WaitReady(context.Background(), 20*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "devstack-swarm-worker-1") {
		t.Errorf("err = %v", err)
	}
}

func TestWaitReadyKeepsPollingUntilNodesBecomeReady(t *testing.T) {
	lima := newSim("devstack-swarm-manager-1")
	lima.joined["devstack-swarm-manager-1"] = true
	lima.notReady["devstack-swarm-manager-1"] = true
	c := createCluster(t, lima, &fake{})
	if err := c.recordShape(1, 0); err != nil {
		t.Fatal(err)
	}
	lima.healAfter = 3
	if err := c.WaitReady(context.Background(), 2*time.Second); err != nil {
		t.Error(err)
	}
}

func TestCreateStartsTheFirstManagerBeforeInitialisingTheSwarm(t *testing.T) {
	lima := newSim()
	if err := createCluster(t, lima, &fake{}).Create(context.Background(), defaults(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	start, init := lima.index("start --tty=false devstack-swarm-manager-1"), lima.index("shell devstack-swarm-manager-1 sudo docker swarm init")
	if start < 0 || init < start {
		t.Errorf("start=%d init=%d", start, init)
	}
}

func TestTemplateGivesEveryShellScriptABashShebang(t *testing.T) {
	got := template("devstack-swarm-worker-1", defaults(), false)
	scripts, shebangs := strings.Count(got, "script: |"), strings.Count(got, "script: |\n    #!/bin/bash")
	if scripts != shebangs {
		t.Errorf("%d scripts but %d with a bash shebang (Lima runs a script without one under sh):\n%s", scripts, shebangs, got)
	}
}

func TestTemplateLoadsTheKernelModulesSwarmIngressNeedsBeforeDockerStarts(t *testing.T) {
	got := template("devstack-swarm-worker-1", defaults(), false)
	load, install := strings.Index(got, "modprobe"), strings.Index(got, "get.docker.com")
	if load < 0 || install < 0 || load > install {
		t.Fatalf("modules must load before docker installs (modprobe at %d, install at %d):\n%s", load, install, got)
	}
	for _, m := range []string{"ip_vs", "ip_vs_rr", "xt_ipvs", "vxlan", "br_netfilter"} {
		if !strings.Contains(got, m) {
			t.Errorf("module %s not loaded", m)
		}
	}
}

func TestTemplateDisablesIPv6SoPublishedPortsReachLimaOverIPv4(t *testing.T) {
	got := template("devstack-swarm-worker-1", defaults(), false)
	set, install := strings.Index(got, "net.ipv6.conf.all.disable_ipv6=1"), strings.Index(got, "get.docker.com")
	if set < 0 || install < 0 || set > install {
		t.Fatalf("IPv6 must be disabled before docker installs (sysctl at %d, install at %d):\n%s", set, install, got)
	}
}

func TestCreateWithOtherCountsThanTheExistingClusterFailsNamingBothAndSuggestsDelete(t *testing.T) {
	lima, c := healthyCluster(t, 1, 2)
	o := noArcane()
	o.Managers, o.Workers = 3, 0
	err := c.Create(context.Background(), o, &strings.Builder{})
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{"1 manager", "2 worker", "3 manager", "0 worker", "devstack swarm delete"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err %q lacks %q", err, want)
		}
	}
	if lima.changed() {
		t.Errorf("changed something: %v", lima.calls)
	}
}

func TestCreateWithDifferentCountsFailsBeforeReportingStoppedNodes(t *testing.T) {
	lima, c := healthyCluster(t, 1, 2)
	lima.vms["devstack-swarm-worker-1"] = "Stopped"
	o := noArcane()
	o.Workers = 1
	err := c.Create(context.Background(), o, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "devstack swarm delete") {
		t.Errorf("err = %v", err)
	}
}

func TestCreateWithAStoppedNodeFailsNamingItAndSuggestsStart(t *testing.T) {
	lima, c := healthyCluster(t, 1, 2)
	lima.vms["devstack-swarm-worker-1"] = "Stopped"
	lima.vms["devstack-swarm-worker-2"] = "Stopped"
	err := c.Create(context.Background(), noArcane(), &strings.Builder{})
	if err == nil {
		t.Fatal("no error")
	}
	for _, want := range []string{"devstack-swarm-worker-1", "devstack-swarm-worker-2", "devstack swarm start"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err %q lacks %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "manager-1") {
		t.Errorf("names a running node: %v", err)
	}
	if lima.changed() {
		t.Errorf("changed something: %v", lima.calls)
	}
}

func TestCreateOnAHealthyClusterChangesNothingAndPrintsTheStatus(t *testing.T) {
	lima, c := healthyCluster(t, 1, 2)
	o := noArcane()
	o.CPUs, o.Memory = 4, "8GiB" // size flags are ignored for existing VMs
	var out strings.Builder
	if err := c.Create(context.Background(), o, &out); err != nil {
		t.Fatal(err)
	}
	if lima.changed() {
		t.Errorf("changed something: %v", lima.calls)
	}
	if !strings.Contains(out.String(), "devstack-swarm-worker-2") || !strings.Contains(out.String(), "context: devstack-swarm") {
		t.Errorf("no status in:\n%s", out.String())
	}
}

func TestCreateWithAMissingWorkerCreatesOnlyThatVMAndJoinsItAsAWorker(t *testing.T) {
	lima, c := healthyCluster(t, 1, 2)
	lima.deleteVM("devstack-swarm-worker-2")
	if err := c.Create(context.Background(), noArcane(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	creates := 0
	for _, call := range lima.calls {
		if strings.HasPrefix(call, "create") {
			creates++
		}
	}
	if creates != 1 || !lima.called("create --name=devstack-swarm-worker-2") {
		t.Errorf("calls = %v", lima.calls)
	}
	if !lima.called("shell devstack-swarm-worker-2 sudo docker swarm join --token WRKTOKEN 192.168.104.7:2377") {
		t.Errorf("calls = %v", lima.calls)
	}
	if lima.called("shell devstack-swarm-worker-1 sudo docker swarm") {
		t.Error("touched an intact node")
	}
}

func TestCreateRemovesTheStaleDownEntryOfARecreatedNode(t *testing.T) {
	lima, c := healthyCluster(t, 1, 2)
	lima.deleteVM("devstack-swarm-worker-2")
	if err := c.Create(context.Background(), noArcane(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if !lima.called("shell devstack-swarm-manager-1 sudo docker node rm --force devstack-swarm-worker-2") {
		t.Errorf("calls = %v", lima.calls)
	}
	if len(lima.stale) != 0 {
		t.Errorf("stale entries left: %v", lima.stale)
	}
}

func TestCreateRejoinsAMissingFirstManagerThroughASurvivingManagerAsAManager(t *testing.T) {
	lima, c := healthyCluster(t, 3, 0)
	lima.deleteVM("devstack-swarm-manager-1")
	if err := c.Create(context.Background(), defaults3(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if !lima.called("shell devstack-swarm-manager-1 sudo docker swarm join --token MGRTOKEN") {
		t.Errorf("calls = %v", lima.calls)
	}
	if !lima.called("shell devstack-swarm-manager-2 sudo docker node demote devstack-swarm-manager-1") {
		t.Errorf("stale manager not demoted: %v", lima.calls)
	}
	if !lima.called("shell devstack-swarm-manager-2 sudo docker node rm --force devstack-swarm-manager-1") {
		t.Errorf("stale manager not removed: %v", lima.calls)
	}
}

func defaults3() Options {
	o := noArcane()
	o.Managers, o.Workers = 3, 0
	return o
}

func TestCreateRepointsTheContextWhenTheFirstManagerIsRecreated(t *testing.T) {
	lima, c := healthyCluster(t, 3, 0)
	lima.deleteVM("devstack-swarm-manager-1")
	docker := &fake{}
	c.Docker = docker.run
	if err := c.Create(context.Background(), defaults3(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if !docker.called("context create devstack-swarm --docker host=unix:///lima/devstack-swarm-manager-1/sock/docker.sock") {
		t.Errorf("docker calls = %v", docker.calls)
	}
}

func TestCreateFailsSuggestingDeleteWhenNoManagerSurvives(t *testing.T) {
	lima, c := healthyCluster(t, 1, 2)
	lima.deleteVM("devstack-swarm-manager-1")
	err := c.Create(context.Background(), noArcane(), &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "devstack swarm delete") {
		t.Errorf("err = %v", err)
	}
	if lima.called("create") || lima.called("start") {
		t.Errorf("created a VM: %v", lima.calls)
	}
}

func TestCreateJoinsARunningVMThatIsNotInTheSwarmWithoutCreatingIt(t *testing.T) {
	lima, c := healthyCluster(t, 1, 2)
	lima.joined["devstack-swarm-worker-2"] = false
	if err := c.Create(context.Background(), noArcane(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if lima.called("create") {
		t.Errorf("created a VM: %v", lima.calls)
	}
	if !lima.called("shell devstack-swarm-worker-2 sudo docker swarm join --token WRKTOKEN") {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateInitialisesTheSwarmWhenAnEarlierCreateFailedBeforeInit(t *testing.T) {
	lima, c := healthyCluster(t, 1, 2)
	for n := range lima.joined {
		lima.joined[n] = false
	}
	if err := c.Create(context.Background(), noArcane(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if !lima.called("shell devstack-swarm-manager-1 sudo docker swarm init") || !lima.joined["devstack-swarm-worker-1"] || !lima.joined["devstack-swarm-worker-2"] {
		t.Errorf("calls = %v", lima.calls)
	}
}

func TestCreateFinishingAHalfBuiltClusterFailsNamingNodesNotReadyWithinTheTimeout(t *testing.T) {
	lima, c := healthyCluster(t, 1, 2)
	lima.deleteVM("devstack-swarm-worker-2")
	lima.notReady["devstack-swarm-worker-2"] = true
	o := noArcane()
	o.Timeout = 20 * time.Millisecond
	err := c.Create(context.Background(), o, &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "devstack-swarm-worker-2") || !strings.Contains(err.Error(), "devstack swarm status") {
		t.Errorf("err = %v", err)
	}
}

func TestCreateRecreatesAVMDeletedByHandWhoseNodeIsStillListedReady(t *testing.T) {
	lima, c := healthyCluster(t, 1, 2)
	lima.deleteVM("devstack-swarm-worker-2")
	delete(lima.stale, "devstack-swarm-worker-2")
	lima.ghost["devstack-swarm-worker-2"] = true
	var out strings.Builder
	if err := c.Create(context.Background(), noArcane(), &out); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "healthy") || !lima.called("create --name=devstack-swarm-worker-2") {
		t.Errorf("out = %s\ncalls = %v", out.String(), lima.calls)
	}
	if len(lima.ghost) != 0 || !lima.joined["devstack-swarm-worker-2"] {
		t.Errorf("ghost = %v, calls = %v", lima.ghost, lima.calls)
	}
}

func TestCreateRejoinsAnExistingVMWhoseNodeEntryIsDown(t *testing.T) {
	lima, c := healthyCluster(t, 1, 2)
	lima.joined["devstack-swarm-worker-2"] = false
	lima.stale["devstack-swarm-worker-2"] = true
	if err := c.Create(context.Background(), noArcane(), &strings.Builder{}); err != nil {
		t.Fatal(err)
	}
	if lima.called("create") {
		t.Errorf("created a VM: %v", lima.calls)
	}
	if !lima.called("shell devstack-swarm-manager-1 sudo docker node rm --force devstack-swarm-worker-2") ||
		!lima.called("shell devstack-swarm-worker-2 sudo docker swarm join --token WRKTOKEN") {
		t.Errorf("calls = %v", lima.calls)
	}
	if lima.index("shell devstack-swarm-worker-2 sudo docker swarm leave") > lima.index("shell devstack-swarm-worker-2 sudo docker swarm join") {
		t.Errorf("leave after join: %v", lima.calls)
	}
}

func TestCreateFailsNamingTheStaleManagerWhenItCannotBeDemoted(t *testing.T) {
	lima, c := healthyCluster(t, 3, 0)
	lima.deleteVM("devstack-swarm-manager-3")
	lima.failDem = true
	err := c.Create(context.Background(), defaults3(), &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "devstack-swarm-manager-3") || !strings.Contains(err.Error(), "demote") {
		t.Errorf("err = %v", err)
	}
	if lima.called("shell devstack-swarm-manager-3 sudo docker swarm join") {
		t.Errorf("joined despite the stale entry: %v", lima.calls)
	}
}

func TestCreateFailsNamingTheNodeWhenItsStaleEntryCannotBeRemoved(t *testing.T) {
	lima, c := healthyCluster(t, 1, 2)
	lima.deleteVM("devstack-swarm-worker-2")
	lima.failRm = "devstack-swarm-worker-2"
	err := c.Create(context.Background(), noArcane(), &strings.Builder{})
	if err == nil || !strings.Contains(err.Error(), "devstack-swarm-worker-2") {
		t.Errorf("err = %v", err)
	}
}

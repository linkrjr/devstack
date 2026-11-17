package swarm

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DockerVersion is the Docker Engine version installed on every node.
const DockerVersion = "27.5.1"

const (
	swarmPort = "2377"
	gib       = int64(1) << 30
	mib       = int64(1) << 20
)

// Options are the sizes and timeout given to `swarm create`.
type Options struct {
	Managers, Workers, CPUs int
	Memory, Disk            string // Lima-style sizes such as 2GiB or 512MiB
	Timeout                 time.Duration
	NoArcane                bool // build the plain cluster, without Arcane
}

var sizeRe = regexp.MustCompile(`^(\d+)(MiB|GiB|MB|GB)$`)

// parseSize converts a Lima-style size to bytes.
func parseSize(s string) (int64, bool) {
	m := sizeRe.FindStringSubmatch(s)
	if m == nil {
		return 0, false
	}
	n, _ := strconv.ParseInt(m[1], 10, 64)
	if strings.HasPrefix(m[2], "G") {
		return n * gib, true
	}
	return n * mib, true
}

// Validate checks every flag before anything is created.
func (o Options) Validate() error {
	if o.Managers != 1 && o.Managers != 3 && o.Managers != 5 {
		return fmt.Errorf("--managers must be 1, 3 or 5 (got %d)", o.Managers)
	}
	if o.Workers < 0 || o.Workers > 5 {
		return fmt.Errorf("--workers must be 0 to 5 (got %d)", o.Workers)
	}
	if o.CPUs < 1 {
		return fmt.Errorf("--cpus must be at least 1 (got %d)", o.CPUs)
	}
	if b, ok := parseSize(o.Memory); !ok || b < gib {
		return fmt.Errorf("--memory must be at least 1GiB, like 2GiB or 1024MiB (got %q)", o.Memory)
	}
	if b, ok := parseSize(o.Disk); !ok || b < 10*gib {
		return fmt.Errorf("--disk must be at least 10GiB, like 20GiB (got %q)", o.Disk)
	}
	return nil
}

// template renders the Lima config of one node. Only the first manager
// forwards guest ports (and the Docker socket) to the Mac.
func template(name string, o Options, first bool) string {
	forwards := `- guestPortRange: [1, 65535]
  ignore: true`
	if first {
		forwards = `- guestSocket: "/var/run/docker.sock"
  hostSocket: "{{.Dir}}/sock/docker.sock"`
	}
	return fmt.Sprintf(`minimumLimaVersion: 1.0.0
vmType: vz
base:
- template:_images/ubuntu-24.04
cpus: %d
memory: %q
disk: %q
networks:
- lima: user-v2
containerd:
  system: false
  user: false
provision:
- mode: system
  script: |
    #!/bin/bash
    hostnamectl set-hostname %s
- mode: system
  script: |
    #!/bin/bash
    set -eux -o pipefail
    modules="ip_vs ip_vs_rr xt_ipvs vxlan br_netfilter"
    printf '%%s\n' $modules > /etc/modules-load.d/devstack-swarm.conf
    for m in $modules; do modprobe "$m"; done
    # Lima's guest agent dials a port that dockerd listens on over IPv6 as
    # [::1], which skips Swarm's IPv4 ingress DNAT. Without IPv6, dockerd binds
    # IPv4 and the forward reaches the routing mesh.
    echo net.ipv6.conf.all.disable_ipv6=1 > /etc/sysctl.d/99-devstack-swarm.conf
    echo net.ipv6.conf.default.disable_ipv6=1 >> /etc/sysctl.d/99-devstack-swarm.conf
    sysctl --system
- mode: system
  script: |
    #!/bin/bash
    set -eux -o pipefail
    command -v docker >/dev/null 2>&1 && exit 0
    export DEBIAN_FRONTEND=noninteractive
    curl -fsSL https://get.docker.com | VERSION=%s sh
- mode: yq
  path: /etc/systemd/system/docker.socket.d/override.conf
  format: ini
  expression: .Socket.SocketUser="{{.User}}"
probes:
- script: |
    #!/bin/bash
    set -eux -o pipefail
    timeout 120s bash -c "until command -v docker >/dev/null 2>&1 && pgrep dockerd; do sleep 3; done"
  hint: See "/var/log/cloud-init-output.log" in the guest
portForwards:
%s
`, o.CPUs, o.Memory, o.Disk, name, DockerVersion, forwards)
}

var inetRe = regexp.MustCompile(`src (\d+\.\d+\.\d+\.\d+)`)

// Create builds a new cluster: it boots the VMs, forms the Swarm, adds the
// docker context and waits for every node to be Ready.
func (c *Cluster) Create(ctx context.Context, o Options, w io.Writer) error {
	if err := o.Validate(); err != nil {
		return err
	}
	vms, err := c.vms(ctx)
	if err != nil {
		return err
	}
	if len(vms) > 0 {
		return c.resume(ctx, o, vms, w)
	}
	if err := c.recordCluster(record{Shape: Shape{o.Managers, o.Workers}, Arcane: !o.NoArcane}); err != nil {
		return err
	}
	first := nodeName(roleManager, 1)
	var addr string
	var worker, manager string // join tokens
	for _, n := range nodesOf(Shape{o.Managers, o.Workers}) {
		if err := c.boot(ctx, n.name, o, n.name == first, w); err != nil {
			return err
		}
		if n.name == first {
			if addr, err = c.initSwarm(ctx, first); err != nil {
				return err
			}
			fmt.Fprintf(w, "initialised the swarm on %s\n", first)
			if manager, err = c.token(ctx, first, roleManager); err != nil {
				return err
			}
			if worker, err = c.token(ctx, first, roleWorker); err != nil {
				return err
			}
			continue
		}
		tok := worker
		if n.role == roleManager {
			tok = manager
		}
		if _, err := c.Lima(ctx, "shell", n.name, "sudo", "docker", "swarm", "join", "--token", tok, addr+":"+swarmPort); err != nil {
			return fmt.Errorf("%s cannot join the swarm: %w", n.name, err)
		}
		fmt.Fprintf(w, "joined %s as %s\n", n.name, n.role)
	}
	if err := c.addContext(ctx, first); err != nil {
		return err
	}
	fmt.Fprintf(w, "added docker context %s\n", ContextName)
	if err := c.WaitReady(ctx, o.Timeout); err != nil {
		return err
	}
	if !o.NoArcane {
		if err := c.setupArcane(ctx, Shape{o.Managers, o.Workers}, o.Timeout, w); err != nil {
			return err
		}
		c.ensureRoute(ctx, w)
	}
	if err := c.Status(ctx, w); err != nil {
		return err
	}
	if !o.NoArcane {
		if err := c.printArcane(w); err != nil {
			return err
		}
	}
	fmt.Fprintf(w, "\nlist the nodes: docker --context %s node ls\n", ContextName)
	fmt.Fprintf(w, "published service ports are reachable on 127.0.0.1 (forwarded from %s)\n", first)
	return nil
}

// nodesOf lists the nodes of a shape, managers first.
func nodesOf(s Shape) []node {
	var nodes []node
	for i := 1; i <= s.Managers; i++ {
		nodes = append(nodes, node{nodeName(roleManager, i), roleManager})
	}
	for i := 1; i <= s.Workers; i++ {
		nodes = append(nodes, node{nodeName(roleWorker, i), roleWorker})
	}
	return nodes
}

// boot creates and starts one node VM.
func (c *Cluster) boot(ctx context.Context, name string, o Options, first bool, w io.Writer) error {
	f, err := os.CreateTemp("", name+"-*.yaml")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err := f.WriteString(template(name, o, first)); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Fprintf(w, "creating %s\n", name)
	if _, err := c.Lima(ctx, "create", "--name="+name, "--tty=false", f.Name()); err != nil {
		return fmt.Errorf("cannot create %s: %w", name, err)
	}
	if _, err := c.Lima(ctx, "start", "--tty=false", name); err != nil {
		return fmt.Errorf("cannot start %s: %w", name, err)
	}
	fmt.Fprintf(w, "started %s\n", name)
	return nil
}

// address returns the user-v2 address of a node: the source of its default
// route (with user-v2 the VM has no separate lima0 interface).
func (c *Cluster) address(ctx context.Context, name string) (string, error) {
	out, err := c.Lima(ctx, "shell", name, "ip", "-4", "route", "get", "1.1.1.1")
	m := inetRe.FindStringSubmatch(out)
	if err != nil || m == nil {
		return "", fmt.Errorf("cannot read the user-v2 address of %s: %v", name, err)
	}
	return m[1], nil
}

// initSwarm runs swarm init on the first manager, advertising its user-v2
// address, and returns that address.
func (c *Cluster) initSwarm(ctx context.Context, name string) (string, error) {
	addr, err := c.address(ctx, name)
	if err != nil {
		return "", err
	}
	if _, err := c.Lima(ctx, "shell", name, "sudo", "docker", "swarm", "init", "--advertise-addr", addr); err != nil {
		return "", fmt.Errorf("cannot initialise the swarm on %s: %w", name, err)
	}
	return addr, nil
}

func (c *Cluster) token(ctx context.Context, manager, role string) (string, error) {
	out, err := c.Lima(ctx, "shell", manager, "sudo", "docker", "swarm", "join-token", "-q", role)
	if err != nil {
		return "", fmt.Errorf("cannot read the %s join token from %s: %w", role, manager, err)
	}
	return strings.TrimSpace(out), nil
}

// addContext points the devstack-swarm docker context at the Docker socket
// Lima forwards from the first manager, replacing any existing one. It never
// makes the context current.
func (c *Cluster) addContext(ctx context.Context, manager string) error {
	vms, err := c.vms(ctx)
	if err != nil {
		return err
	}
	var dir string
	for _, v := range vms {
		if v.Name == manager {
			dir = v.Dir
		}
	}
	if dir == "" {
		return fmt.Errorf("cannot find the directory of %s", manager)
	}
	if c.hasContext(ctx) {
		if _, err := c.Docker(ctx, "context", "rm", "--force", ContextName); err != nil {
			return fmt.Errorf("cannot replace docker context %s: %w", ContextName, err)
		}
	}
	host := "host=unix://" + filepath.Join(dir, "sock", "docker.sock")
	if _, err := c.Docker(ctx, "context", "create", ContextName, "--docker", host); err != nil {
		return fmt.Errorf("cannot create docker context %s: %w", ContextName, err)
	}
	return nil
}

// WaitReady polls until every expected node is Ready, or fails after timeout
// naming the nodes that are not.
func (c *Cluster) WaitReady(ctx context.Context, timeout time.Duration) error {
	every := c.PollEvery
	if every == 0 {
		every = 5 * time.Second
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		pending, err := c.notReady(ctx)
		if err != nil {
			return err
		}
		if len(pending) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("nodes not ready after %s: %s; see `devstack swarm status`", timeout, strings.Join(pending, ", "))
		case <-time.After(every):
		}
	}
}

// notReady returns the expected nodes that are not Ready now.
func (c *Cluster) notReady(ctx context.Context) ([]string, error) {
	vms, err := c.vms(ctx)
	if err != nil {
		return nil, err
	}
	shape, err := c.expected(vms)
	if err != nil {
		return nil, err
	}
	states, err := c.swarmStates(ctx, vms)
	if err != nil {
		return nil, err
	}
	var pending []string
	for _, n := range nodesOf(shape) {
		if states[n.name] != "ready" {
			pending = append(pending, n.name)
		}
	}
	return pending, nil
}

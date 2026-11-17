package swarm

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// Start boots the stopped node VMs, managers first, then waits until every
// node is Ready and, on a cluster with Arcane, until Arcane answers and every
// agent is connected. When VMs are missing it starts the ones that exist and then
// fails naming the missing ones.
func (c *Cluster) Start(ctx context.Context, timeout time.Duration, w io.Writer) error {
	vms, err := c.vms(ctx)
	if err != nil {
		return err
	}
	if len(vms) == 0 {
		return fmt.Errorf("%s: run `devstack swarm create`", noCluster)
	}
	shape, err := c.expected(vms)
	if err != nil {
		return err
	}
	byName := vmsByName(vms)
	var missing []string
	for _, n := range nodesOf(shape) {
		v, ok := byName[n.name]
		if !ok {
			missing = append(missing, n.name)
			continue
		}
		if v.Running() {
			continue
		}
		if _, err := c.Lima(ctx, "start", "--tty=false", n.name); err != nil {
			return fmt.Errorf("cannot start %s: %w", n.name, err)
		}
		fmt.Fprintf(w, "started %s\n", n.name)
	}
	if len(missing) > 0 {
		return fmt.Errorf("missing nodes: %s; run `devstack swarm create`", strings.Join(missing, ", "))
	}
	if err := c.WaitReady(ctx, timeout); err != nil {
		return err
	}
	r, found, err := c.loadRecord()
	if err != nil {
		return err
	}
	// Without a record the saved login is the only sign of Arcane.
	if r.Arcane || !found && c.hadArcane(r) {
		// The route doesn't depend on Arcane being up, so it goes first.
		c.ensureRoute(ctx, w)
		if err := c.awaitArcane(ctx, shape, timeout, w); err != nil {
			return err
		}
	}
	return c.Status(ctx, w)
}

// Stop shuts down the running node VMs, workers first and managers last. The
// VMs, the swarm state and the docker context are kept.
func (c *Cluster) Stop(ctx context.Context, w io.Writer) error {
	vms, err := c.vms(ctx)
	if err != nil {
		return err
	}
	if len(vms) == 0 {
		fmt.Fprintln(w, noCluster)
		return nil
	}
	shape, err := c.expected(vms)
	if err != nil {
		return err
	}
	byName := vmsByName(vms)
	nodes := nodesOf(shape)
	slices.Reverse(nodes)
	for _, n := range nodes {
		if v, ok := byName[n.name]; !ok || !v.Running() {
			continue
		}
		if _, err := c.Lima(ctx, "stop", "--tty=false", n.name); err != nil {
			return fmt.Errorf("cannot stop %s: %w", n.name, err)
		}
		fmt.Fprintf(w, "stopped %s\n", n.name)
	}
	return nil
}

func vmsByName(vms []VM) map[string]VM {
	m := make(map[string]VM, len(vms))
	for _, v := range vms {
		m[v.Name] = v
	}
	return m
}

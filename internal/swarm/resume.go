package swarm

import (
	"context"
	"fmt"
	"io"
	"strings"
)

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// resume handles `swarm create` when swarm VMs already exist: it refuses when
// the requested counts differ or a node is stopped, does nothing to a healthy
// cluster, and otherwise creates the missing VMs and joins every node that is
// not in the swarm, each with its original role.
func (c *Cluster) resume(ctx context.Context, o Options, vms []VM, w io.Writer) error {
	shape, err := c.expected(vms)
	if err != nil {
		return err
	}
	if shape != (Shape{o.Managers, o.Workers}) {
		return fmt.Errorf("a swarm cluster with %s and %s already exists, not %s and %s: run `devstack swarm delete` to build a new one",
			plural(shape.Managers, "manager"), plural(shape.Workers, "worker"),
			plural(o.Managers, "manager"), plural(o.Workers, "worker"))
	}
	byName := map[string]VM{}
	for _, v := range vms {
		byName[v.Name] = v
	}
	nodes := nodesOf(shape)
	var stopped []string
	for _, n := range nodes {
		if v, ok := byName[n.name]; ok && !v.Running() {
			stopped = append(stopped, n.name)
		}
	}
	if len(stopped) > 0 {
		return fmt.Errorf("stopped nodes: %s: run `devstack swarm start` first", strings.Join(stopped, ", "))
	}
	if err := c.checkArcaneChoice(o); err != nil {
		return err
	}
	// Swarm keeps listing the node of a VM deleted by hand as Ready for a few
	// seconds, so a missing VM is never healthy whatever `node ls` says.
	pending, err := c.notReady(ctx)
	if err != nil {
		return err
	}
	if len(byName) == len(nodes) && len(pending) == 0 {
		fmt.Fprintln(w, "the swarm cluster already exists and is healthy")
		return c.finishRerun(ctx, o, shape, w)
	}
	return c.repair(ctx, o, shape, nodes, vms, w)
}

func arcaneChoice(on bool) string {
	if on {
		return "with Arcane"
	}
	return "without Arcane (--no-arcane)"
}

// checkArcaneChoice refuses a re-run that asks for another Arcane choice than
// the cluster was built with, which no repair can change.
func (c *Cluster) checkArcaneChoice(o Options) error {
	r, found, err := c.loadRecord()
	if err != nil {
		return err
	}
	had := r.Arcane
	if !found {
		// Without a record the saved login is the only sign of Arcane.
		had = c.hadArcane(r)
	}
	if had == !o.NoArcane {
		return nil
	}
	return fmt.Errorf("a swarm cluster %s already exists, not %s: run `devstack swarm delete` to build a new one",
		arcaneChoice(had), arcaneChoice(!o.NoArcane))
}

// finishRerun repairs Arcane on a cluster whose nodes are all healthy, adds
// the proxy route if it is missing, and shows the status.
func (c *Cluster) finishRerun(ctx context.Context, o Options, shape Shape, w io.Writer) error {
	if !o.NoArcane {
		if err := c.repairArcane(ctx, shape, o.Timeout, w); err != nil {
			return err
		}
		c.ensureRoute(ctx, w)
	}
	if err := c.Status(ctx, w); err != nil {
		return err
	}
	if !o.NoArcane {
		return c.printArcane(w)
	}
	return nil
}

// repair brings a half-built cluster to completion.
func (c *Cluster) repair(ctx context.Context, o Options, shape Shape, nodes []node, vms []VM, w io.Writer) error {
	byName := map[string]VM{}
	for _, v := range vms {
		byName[v.Name] = v
	}
	first := nodeName(roleManager, 1)
	states, err := c.swarmStates(ctx, vms)
	if err != nil {
		return err
	}
	var addr, mgr string // address and name of the manager that holds the swarm
	var worker, manager string
	if len(states) == 0 {
		// Nobody answers: the swarm was never initialised, or no manager survives.
		if _, ok := byName[first]; !ok {
			return fmt.Errorf("no manager of the swarm survives: run `devstack swarm delete`, then `devstack swarm create`")
		}
		mgr = first
		if addr, err = c.initSwarm(ctx, mgr); err != nil {
			return fmt.Errorf("%w: if the swarm is broken, run `devstack swarm delete`", err)
		}
		fmt.Fprintf(w, "initialised the swarm on %s\n", mgr)
	} else {
		for _, n := range nodes {
			if _, ok := byName[n.name]; ok && n.role == roleManager && states[n.name] == "ready" {
				mgr = n.name
				break
			}
		}
		if mgr == "" {
			return fmt.Errorf("no manager of the swarm is ready: run `devstack swarm delete`, then `devstack swarm create`")
		}
		if addr, err = c.address(ctx, mgr); err != nil {
			return err
		}
	}
	if manager, err = c.token(ctx, mgr, roleManager); err != nil {
		return err
	}
	if worker, err = c.token(ctx, mgr, roleWorker); err != nil {
		return err
	}
	firstBooted := false
	for _, n := range nodes {
		_, exists := byName[n.name]
		state, listed := states[n.name]
		if exists && (state == "ready" || n.name == mgr) {
			continue
		}
		if !exists {
			if err := c.boot(ctx, n.name, o, n.name == first, w); err != nil {
				return err
			}
			firstBooted = firstBooted || n.name == first
		} else if listed {
			// The VM is up but the swarm lists it Down: drop its old membership.
			c.Lima(ctx, "shell", n.name, "sudo", "docker", "swarm", "leave", "--force")
		}
		if listed {
			if err := c.forget(ctx, mgr, n); err != nil {
				return err
			}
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
	if firstBooted || !c.hasContext(ctx) {
		if err := c.addContext(ctx, first); err != nil {
			return err
		}
		fmt.Fprintf(w, "added docker context %s\n", ContextName)
	}
	if err := c.WaitReady(ctx, o.Timeout); err != nil {
		return err
	}
	return c.finishRerun(ctx, o, shape, w)
}

// forget removes the stale entry a deleted or broken node left in the swarm, so
// the node does not appear twice once it joins again. Managers are demoted
// first.
func (c *Cluster) forget(ctx context.Context, mgr string, n node) error {
	if n.role == roleManager {
		if _, err := c.Lima(ctx, "shell", mgr, "sudo", "docker", "node", "demote", n.name); err != nil {
			return fmt.Errorf("cannot demote the stale manager %s: %w", n.name, err)
		}
	}
	if _, err := c.Lima(ctx, "shell", mgr, "sudo", "docker", "node", "rm", "--force", n.name); err != nil {
		return fmt.Errorf("cannot remove the stale entry of %s: %w", n.name, err)
	}
	return nil
}

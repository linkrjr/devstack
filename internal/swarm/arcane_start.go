package swarm

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"
)

// startError says what is not up after a start and where to look.
func startError(what string, err error) error {
	return fmt.Errorf("Arcane is not up: %s: %w; run `devstack swarm status`", what, err)
}

// startAdvice swaps the advice of an Arcane setup error, which is for create,
// for the one start gives: start doesn't finish a setup, so it points at status.
func startAdvice(err error) error {
	return fmt.Errorf("%s; run `devstack swarm status`", strings.TrimSuffix(err.Error(), finishAdvice))
}

// awaitArcane waits, within timeout, until Arcane answers and every agent is
// connected. An agent that does not reconnect on its own is enrolled again:
// its enrollment token is single use and the container still holds it.
//
// timeout is one deadline for the whole phase. The manager may use up to three
// quarters of it, so agents always keep a quarter. Half of what is left is the
// grace period all agents share to reconnect on their own; the other half goes
// to enrolling the ones still down, waiting for them and binding the nodes.
func (c *Cluster) awaitArcane(ctx context.Context, shape Shape, timeout time.Duration, w io.Writer) error {
	login, ok, err := c.loadArcane()
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("cannot start Arcane: its saved login %s is missing; run `devstack swarm status`", c.ArcanePath)
	}
	deadline := time.Now().Add(timeout)
	first := nodeName(roleManager, 1)
	if err := c.waitArcane(ctx, timeout*3/4); err != nil {
		return startError("the manager on "+first, err)
	}
	var agents []string
	for _, n := range nodesOf(shape) {
		if n.name != first {
			agents = append(agents, n.name)
		}
	}
	if len(agents) == 0 {
		return nil
	}
	if err := c.startStoppedAgents(ctx, agents, w); err != nil {
		return startAdvice(err)
	}
	err = c.waitAgents(ctx, login, agents, time.Until(deadline)/2)
	if err == nil || ctx.Err() != nil {
		return ctx.Err()
	}
	stuck, err := c.disconnected(ctx, login, agents)
	if err != nil {
		return startError("cannot read the agents from Arcane", err)
	}
	if len(stuck) == 0 {
		return nil
	}
	if err := c.reenrollAgents(ctx, login, first, stuck, w); err != nil {
		return startAdvice(err)
	}
	// Binding keeps a quarter of what is left after the grace period.
	if err := c.waitAgents(ctx, login, stuck, time.Until(deadline)*3/4); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return startAdvice(err)
	}
	if err := c.bindNodes(ctx, login, first, time.Until(deadline)); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return startAdvice(err)
	}
	return nil
}

// startStoppedAgents starts the agent containers that exited, as they do when
// stopped by hand: the restart policy leaves those be. They share the wait of
// the agents that are already running.
func (c *Cluster) startStoppedAgents(ctx context.Context, nodes []string, w io.Writer) error {
	for _, n := range nodes {
		state, err := c.containerState(ctx, n, arcaneAgentName)
		if err != nil {
			return arcaneError(n, "look for the Arcane agent", err)
		}
		if state != "exited" && state != "created" {
			continue
		}
		if _, err := c.Lima(ctx, "shell", n, "sudo", "docker", "start", arcaneAgentName); err != nil {
			return arcaneError(n, "start the Arcane agent", err)
		}
		fmt.Fprintf(w, "started the Arcane agent on %s\n", n)
	}
	return nil
}

// containerState is the state of the container name on node, empty when there
// is none.
func (c *Cluster) containerState(ctx context.Context, node, name string) (string, error) {
	out, err := c.Lima(ctx, "shell", node, "sudo", "docker", "ps", "-a", "--filter", "name=^"+name+"$", "--format", "{{.State}}")
	return strings.TrimSpace(out), err
}

// wipeContainer removes the container name on node and the volume holding its
// data, so the next one starts with nothing left of an old registration.
func (c *Cluster) wipeContainer(ctx context.Context, node, name, volume string) error {
	if _, err := c.Lima(ctx, "shell", node, "sudo", "docker", "rm", "-f", name); err != nil {
		return err
	}
	_, err := c.Lima(ctx, "shell", node, "sudo", "docker", "volume", "rm", "-f", volume)
	return err
}

// disconnected returns the nodes among nodes whose agent Arcane does not show
// as connected, listed or not. It fails when Arcane cannot be asked, which says
// nothing about the agents.
func (c *Cluster) disconnected(ctx context.Context, login ArcaneLogin, nodes []string) ([]string, error) {
	connected, err := c.Arcane.ConnectedAgents(ctx, login.APIKey)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, n := range nodes {
		if !connected[n] {
			out = append(out, n)
		}
	}
	return out, nil
}

// reenrollAgents replaces the agent container, and the data it holds, on each
// node with one enrolled by a new token. Every token and image is fetched
// before the first agent is removed, so a failure there leaves them all.
func (c *Cluster) reenrollAgents(ctx context.Context, login ArcaneLogin, first string, nodes []string, w io.Writer) error {
	addr, err := c.address(ctx, first)
	if err != nil {
		return arcaneError(first, "read its address", err)
	}
	tokens := make([]string, len(nodes))
	for i, n := range nodes {
		fmt.Fprintf(w, "the Arcane agent on %s did not reconnect: enrolling it again\n", n)
		if tokens[i], err = c.prepareAgent(ctx, login, n, w); err != nil {
			return err
		}
	}
	for i, n := range nodes {
		if err := c.wipeContainer(ctx, n, arcaneAgentName, arcaneAgentDataVol); err != nil {
			return arcaneError(n, "remove the old Arcane agent", err)
		}
		if err := c.runAgent(ctx, n, "http://"+addr+":"+arcanePort, tokens[i], w); err != nil {
			return err
		}
	}
	return nil
}

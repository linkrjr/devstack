package swarm

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

// startError says what is not up after a start and where to look.
func startError(what string, err error) error {
	return fmt.Errorf("Arcane is not up: %s: %w; run `devstack swarm status`", what, err)
}

// awaitArcane waits, within timeout, until Arcane answers and every agent is
// connected. An agent that does not reconnect on its own is enrolled again:
// its enrollment token is single use and the container still holds it.
func (c *Cluster) awaitArcane(ctx context.Context, shape Shape, timeout time.Duration, w io.Writer) error {
	login, ok, err := c.loadArcane()
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("cannot start Arcane: its saved login %s is missing", c.ArcanePath)
	}
	began := time.Now()
	first := nodeName(roleManager, 1)
	if err := c.waitArcane(ctx, timeout); err != nil {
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
	// Half of what is left goes to agents reconnecting on their own.
	left := timeout - time.Since(began)
	err = c.waitAgents(ctx, login, agents, left/2)
	if err == nil || ctx.Err() != nil {
		return ctx.Err()
	}
	stuck := c.disconnected(ctx, login, agents)
	if len(stuck) == 0 {
		return nil
	}
	if err := c.reenrollAgents(ctx, login, first, stuck, w); err != nil {
		return err
	}
	left = timeout - time.Since(began)
	if err := c.waitAgents(ctx, login, stuck, left); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		// waitAgents wraps its cause in arcaneError, whose advice is for create.
		return startError("the agents on "+strings.Join(c.disconnected(ctx, login, stuck), ", ")+" are not connected", errors.Unwrap(err))
	}
	return c.bindNodes(ctx, login, first, left)
}

// disconnected returns the nodes among nodes whose agent Arcane does not list
// as connected; when it cannot be asked, all of them.
func (c *Cluster) disconnected(ctx context.Context, login ArcaneLogin, nodes []string) []string {
	connected, err := c.Arcane.ConnectedAgents(ctx, login.APIKey)
	var out []string
	for _, n := range nodes {
		if err != nil || !connected[n] {
			out = append(out, n)
		}
	}
	return out
}

// reenrollAgents replaces the agent container, and the data it holds, on each
// node with one enrolled by a new token.
func (c *Cluster) reenrollAgents(ctx context.Context, login ArcaneLogin, first string, nodes []string, w io.Writer) error {
	addr, err := c.address(ctx, first)
	if err != nil {
		return arcaneError(first, "read its address", err)
	}
	for _, n := range nodes {
		fmt.Fprintf(w, "the Arcane agent on %s did not reconnect: enrolling it again\n", n)
		if _, err := c.Lima(ctx, "shell", n, "sudo", "docker", "rm", "-f", arcaneAgentName); err != nil {
			return arcaneError(n, "remove the Arcane agent", err)
		}
		if _, err := c.Lima(ctx, "shell", n, "sudo", "docker", "volume", "rm", "-f", arcaneAgentDataVol); err != nil {
			return arcaneError(n, "remove the Arcane agent data", err)
		}
		if err := c.enrollAgent(ctx, login, n, "http://"+addr+":"+arcanePort, w); err != nil {
			return err
		}
	}
	return nil
}

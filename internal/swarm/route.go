package swarm

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// ensureRoute adds Arcane's name to the devstack proxy, starting the proxy if
// needed. The cluster works without it, so a failure (no local Docker, the
// proxy's port taken) is a warning that names the direct URL; a later create
// or start adds the route.
func (c *Cluster) ensureRoute(ctx context.Context, w io.Writer) {
	if c.AddRoute == nil {
		return
	}
	port, _ := strconv.Atoi(arcanePort)
	local := c.localContext(ctx)
	// The route is asked for again either way, which also starts a stopped
	// proxy, but only a new one is worth a line.
	existed := c.hasLeftoverRoute(ctx, local)
	url, err := c.AddRoute(ctx, port, local)
	if err != nil {
		fmt.Fprintf(w, "devstack: warning: cannot add the Arcane route to the devstack proxy: %v; Arcane is still at %s\n", err, ArcaneDirectURL)
		return
	}
	if !existed {
		fmt.Fprintf(w, "added route %s\n", url)
	}
	if err := c.rememberLocalContext(local); err != nil {
		fmt.Fprintf(w, "devstack: warning: cannot record the docker context of the Arcane route: %v\n", err)
	}
}

// localContext is the Mac's own docker context, the one the Arcane route lives
// on: the one recorded when the route was added, else the current one. The
// swarm's context points at the VMs, so while it is current and nothing is
// recorded the answer is empty rather than a guess.
func (c *Cluster) localContext(ctx context.Context) string {
	if r, ok, _ := c.loadRecord(); ok && r.LocalContext != "" {
		return r.LocalContext
	}
	current, err := c.Docker(ctx, "context", "show")
	if name := strings.TrimSpace(current); err == nil && name != ContextName {
		return name
	}
	return ""
}

// rememberLocalContext records the context the route was added on, so a later
// start or delete finds it even while the swarm context is the current one.
func (c *Cluster) rememberLocalContext(name string) error {
	r, ok, err := c.loadRecord()
	if err != nil || !ok || name == "" || r.LocalContext == name {
		return err
	}
	r.LocalContext = name
	return c.recordCluster(r)
}

// removeRoute takes Arcane's name off the devstack proxy, which goes if no
// project needs it. Delete never fails on it: a warning says what is left.
func (c *Cluster) removeRoute(ctx context.Context, local string, w io.Writer) {
	if c.RemoveRoute == nil {
		return
	}
	if err := c.RemoveRoute(ctx, local); err != nil {
		fmt.Fprintf(w, "devstack: warning: cannot remove the Arcane route from the devstack proxy: %v\n", err)
		return
	}
	fmt.Fprintln(w, "removed the Arcane route")
}

// hasLeftoverRoute reports whether the proxy still carries a route, which
// outlives the cluster's record and login when it could not be removed.
func (c *Cluster) hasLeftoverRoute(ctx context.Context, local string) bool {
	return c.HasRoute != nil && c.HasRoute(ctx, local)
}

// hadArcane reports whether the cluster was built with Arcane, going by the
// recorded choice r or a saved login (a create that failed early leaves either).
func (c *Cluster) hadArcane(r record) bool {
	if r.Arcane {
		return true
	}
	_, err := os.Stat(c.ArcanePath)
	return err == nil
}

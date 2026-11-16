package swarm

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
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
	url, err := c.AddRoute(ctx, port)
	if err != nil {
		fmt.Fprintf(w, "devstack: warning: cannot add the Arcane route to the devstack proxy: %v; Arcane is still at %s\n", err, ArcaneDirectURL)
		return
	}
	fmt.Fprintf(w, "added route %s\n", url)
}

// removeRoute takes Arcane's name off the devstack proxy, which goes if no
// project needs it. Delete never fails on it: a warning says what is left.
func (c *Cluster) removeRoute(ctx context.Context, w io.Writer) {
	if c.RemoveRoute == nil {
		return
	}
	if err := c.RemoveRoute(ctx); err != nil {
		fmt.Fprintf(w, "devstack: warning: cannot remove the Arcane route from the devstack proxy: %v\n", err)
		return
	}
	fmt.Fprintln(w, "removed the Arcane route")
}

// hasLeftoverRoute reports whether the proxy still carries a route, which
// outlives the cluster's record and login when it could not be removed.
func (c *Cluster) hasLeftoverRoute(ctx context.Context) bool {
	return c.HasRoute != nil && c.HasRoute(ctx)
}

// hadArcane reports whether the cluster was built with Arcane, going by the
// recorded choice or a saved login (a create that failed early leaves either).
func (c *Cluster) hadArcane() bool {
	if r, ok, _ := c.loadRecord(); ok && r.Arcane {
		return true
	}
	_, err := os.Stat(c.ArcanePath)
	return err == nil
}

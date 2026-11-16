package swarm

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
)

// Delete removes every swarm VM, the recorded shape, the saved Arcane login, the docker context and
// the Arcane route, switching to the default context first when the swarm one is current.
func (c *Cluster) Delete(ctx context.Context, w io.Writer) error {
	vms, err := c.vms(ctx)
	if err != nil {
		return err
	}
	removed := len(vms) > 0
	arcane := c.hadArcane()
	for _, v := range vms {
		if _, err := c.Lima(ctx, "delete", "--force", v.Name); err != nil {
			return fmt.Errorf("cannot delete %s: %w", v.Name, err)
		}
		fmt.Fprintf(w, "deleted %s\n", v.Name)
	}
	if _, ok, _ := c.loadShape(); ok {
		removed = true
	}
	if err := os.Remove(c.ShapePath); err != nil && !os.IsNotExist(err) {
		return err
	}
	if err := os.Remove(c.ArcanePath); err != nil && !os.IsNotExist(err) {
		return err
	}
	if c.hasContext(ctx) {
		removed = true
		// A failing `context show` just means we cannot tell; skip the switch.
		if current, err := c.Docker(ctx, "context", "show"); err == nil && strings.TrimSpace(current) == ContextName {
			if _, err := c.Docker(ctx, "context", "use", "default"); err != nil {
				return fmt.Errorf("cannot switch to the default docker context: %w", err)
			}
		}
		if _, err := c.Docker(ctx, "context", "rm", "--force", ContextName); err != nil {
			return fmt.Errorf("cannot remove docker context %s: %w", ContextName, err)
		}
	}
	// The route lives on the Mac's Docker, so it goes once the swarm context is
	// off the current one; a route a first delete left behind goes too.
	if arcane || c.hasLeftoverRoute(ctx) {
		removed = true
		c.removeRoute(ctx, w)
	}
	if !removed {
		fmt.Fprintln(w, noCluster)
	}
	return nil
}

// hasContext reports whether the swarm docker context exists; an unusable
// docker CLI counts as absent.
func (c *Cluster) hasContext(ctx context.Context) bool {
	out, err := c.Docker(ctx, "context", "ls", "--quiet")
	if err != nil {
		return false
	}
	for _, name := range strings.Fields(out) {
		if name == ContextName {
			return true
		}
	}
	return false
}

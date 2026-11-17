package swarm

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
)

// Delete removes every swarm VM, the recorded shape, the saved Arcane login, the docker context and
// the Arcane route, switching back to the Mac's recorded context (else the default one) first when
// the swarm one is current.
func (c *Cluster) Delete(ctx context.Context, w io.Writer) error {
	vms, err := c.vms(ctx)
	if err != nil {
		return err
	}
	removed := len(vms) > 0
	rec, recorded, _ := c.loadRecord()
	arcane := c.hadArcane(rec)
	// Read before the swarm context is switched off and the record is removed.
	local := c.localContext(ctx)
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
			if err := c.switchOffSwarmContext(ctx, local); err != nil {
				return err
			}
		}
		if _, err := c.Docker(ctx, "context", "rm", "--force", ContextName); err != nil {
			return fmt.Errorf("cannot remove docker context %s: %w", ContextName, err)
		}
	}
	// The route lives on the Mac's Docker, so it goes once the swarm context is
	// off the current one. A route a first delete left behind goes too, which
	// only needs looking for when no record says what the cluster was.
	if arcane || (!recorded && c.hasLeftoverRoute(ctx, local)) {
		removed = true
		c.removeRoute(ctx, local, w)
	}
	if !removed {
		fmt.Fprintln(w, noCluster)
	}
	return nil
}

// switchOffSwarmContext makes the Mac's own context current again: local, or
// the default one when it is not known or cannot be used any more.
func (c *Cluster) switchOffSwarmContext(ctx context.Context, local string) error {
	if local != "" {
		if _, err := c.Docker(ctx, "context", "use", local); err == nil {
			return nil
		}
	}
	if _, err := c.Docker(ctx, "context", "use", "default"); err != nil {
		return fmt.Errorf("cannot switch to the default docker context: %w", err)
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

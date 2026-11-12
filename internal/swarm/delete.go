package swarm

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
)

// Delete removes every swarm VM, the recorded shape and the docker context,
// switching to the default context first when the swarm one is current.
func (c *Cluster) Delete(ctx context.Context, w io.Writer) error {
	vms, err := c.vms(ctx)
	if err != nil {
		return err
	}
	if len(vms) == 0 {
		fmt.Fprintln(w, noCluster)
		return nil
	}
	for _, v := range vms {
		if _, err := c.Lima(ctx, "delete", "--force", v.Name); err != nil {
			return fmt.Errorf("cannot delete %s: %w", v.Name, err)
		}
		fmt.Fprintf(w, "deleted %s\n", v.Name)
	}
	if err := os.Remove(c.ShapePath); err != nil && !os.IsNotExist(err) {
		return err
	}
	current, err := c.Docker(ctx, "context", "show")
	if err != nil {
		return fmt.Errorf("cannot read the current docker context: %w", err)
	}
	if strings.TrimSpace(current) == ContextName {
		if _, err := c.Docker(ctx, "context", "use", "default"); err != nil {
			return fmt.Errorf("cannot switch to the default docker context: %w", err)
		}
	}
	if _, err := c.Docker(ctx, "context", "rm", "--force", ContextName); err != nil {
		return fmt.Errorf("cannot remove docker context %s: %w", ContextName, err)
	}
	return nil
}

package swarm

import (
	"context"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
)

const noCluster = "no swarm cluster"

type node struct{ name, role string }

// swarmStates maps node hostnames to "ready" or "down" using `docker node ls`
// inside the first running manager. With no running manager it returns nil.
func (c *Cluster) swarmStates(ctx context.Context, vms []VM) (map[string]string, error) {
	for _, v := range vms {
		if !strings.HasPrefix(v.Name, vmPrefix+roleManager) || !v.Running() {
			continue
		}
		out, err := c.Lima(ctx, "shell", v.Name, "sudo", "docker", "node", "ls", "--format", "{{.Hostname}} {{.Status}}")
		if err != nil {
			continue // Docker not up yet on this manager: try the next one
		}
		states := map[string]string{}
		for _, line := range strings.Split(out, "\n") {
			if f := strings.Fields(line); len(f) == 2 {
				states[f[0]] = "down"
				if strings.EqualFold(f[1], "ready") {
					states[f[0]] = "ready"
				}
			}
		}
		return states, nil
	}
	return nil, nil
}

// Status prints one row per expected node, then the docker context name.
func (c *Cluster) Status(ctx context.Context, w io.Writer) error {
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
	var nodes []node
	for i := 1; i <= shape.Managers; i++ {
		nodes = append(nodes, node{nodeName(roleManager, i), roleManager})
	}
	for i := 1; i <= shape.Workers; i++ {
		nodes = append(nodes, node{nodeName(roleWorker, i), roleWorker})
	}
	states, err := c.swarmStates(ctx, vms)
	if err != nil {
		return err
	}
	byName := map[string]VM{}
	for _, v := range vms {
		byName[v.Name] = v
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tROLE\tVM\tSWARM\tCPUS\tMEMORY")
	for _, n := range nodes {
		v, ok := byName[n.name]
		vmState, swarmState, cpus, mem := "missing", "not joined", "-", "-"
		if ok {
			vmState = "stopped"
			if v.Running() {
				vmState = "running"
			}
			cpus, mem = fmt.Sprint(v.CPUs), formatMemory(v.Memory)
			swarmState = "down"
			// A stopped VM stays "down": node ls from a live manager may still list it ready.
			if v.Running() {
				if s, joined := states[n.name]; joined {
					swarmState = s
				} else if states != nil {
					swarmState = "not joined"
				}
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", n.name, n.role, vmState, swarmState, cpus, mem)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(w, "context: %s\n", ContextName)
	return nil
}

func formatMemory(b int64) string {
	const gib, mib = 1 << 30, 1 << 20
	if b%gib == 0 {
		return fmt.Sprintf("%dGiB", b/gib)
	}
	return fmt.Sprintf("%dMiB", b/mib)
}

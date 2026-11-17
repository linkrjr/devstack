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

// arcaneView is what status knows about the cluster's Arcane.
type arcaneView struct {
	login        ArcaneLogin
	loginMissing bool            // the cluster has Arcane but its login file is gone
	up           bool            // the manager answers on the direct URL
	agents       map[string]bool // agent name to connected, nil when it could not be listed
	listErr      error           // why the agents could not be listed, nil when they were not asked for
}

// arcaneView goes by the recorded choice (the saved login when nothing is
// recorded), reads the saved login, asks the manager whether it answers and,
// when it does and nodes has an agent, which agents are connected. It returns
// nil for a cluster without Arcane.
func (c *Cluster) arcaneView(ctx context.Context, nodes []node) (*arcaneView, error) {
	rec, recorded, err := c.loadRecord()
	if err != nil {
		return nil, err
	}
	login, saved, err := c.loadArcane()
	if err != nil {
		return nil, err
	}
	if recorded && !rec.Arcane || !recorded && !saved {
		return nil, nil
	}
	v := &arcaneView{login: login, loginMissing: !saved, up: c.Probe(ctx, ArcaneDirectURL) == nil}
	if v.up && saved && len(nodes) > 1 {
		v.agents, v.listErr = c.Arcane.ConnectedAgents(ctx, login.APIKey)
	}
	return v, nil
}

// column is what the ARCANE column holds for the node n, whose VM is vm when
// it exists. When the agents could not be listed, an existing node is shown
// down, as nothing says its agent is connected.
func (a *arcaneView) column(n node, vm VM, exists bool) string {
	switch {
	case !exists:
		return "none"
	case n.name == nodeName(roleManager, 1):
		if a.up {
			return "manager"
		}
		return "manager down"
	}
	connected, listed := a.agents[n.name]
	switch {
	case listed && connected && vm.Running():
		return "agent connected"
	case listed || a.agents == nil:
		return "agent down"
	}
	return "none"
}

// print writes the Arcane URLs and login, then a note for whatever status could
// not read. path is where the login is saved.
func (a *arcaneView) print(w io.Writer, proxyURL func() (string, error), path string) {
	fmt.Fprintln(w, "\nArcane:")
	if proxyURL != nil {
		if url, err := proxyURL(); err == nil {
			fmt.Fprintf(w, "  proxy URL:  %s\n", url)
		}
	}
	fmt.Fprintf(w, "  direct URL: %s\n", ArcaneDirectURL)
	if a.loginMissing {
		fmt.Fprintf(w, "  Arcane login file is missing: %s; agent states cannot be checked without it\n", path)
		return
	}
	fmt.Fprintf(w, "  username:   %s\n  password:   %s\n", a.login.Username, a.login.Password)
	if a.listErr != nil {
		fmt.Fprintf(w, "  Arcane agent list unavailable: %v\n", a.listErr)
	}
}

// Status prints one row per expected node, then the docker context name and,
// for a cluster with Arcane, the Arcane URLs and login.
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
	nodes := nodesOf(shape)
	states, err := c.swarmStates(ctx, vms)
	if err != nil {
		return err
	}
	byName := map[string]VM{}
	for _, v := range vms {
		byName[v.Name] = v
	}
	arcane, err := c.arcaneView(ctx, nodes)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	header := "NAME\tROLE\tVM\tSWARM\tCPUS\tMEMORY"
	if arcane != nil {
		header += "\tARCANE"
	}
	fmt.Fprintln(tw, header)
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
		row := fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s", n.name, n.role, vmState, swarmState, cpus, mem)
		if arcane != nil {
			row += "\t" + arcane.column(n, v, ok)
		}
		fmt.Fprintln(tw, row)
	}
	if err := tw.Flush(); err != nil {
		return err
	}
	fmt.Fprintf(w, "context: %s\n", ContextName)
	if arcane != nil {
		arcane.print(w, c.ProxyURL, c.ArcanePath)
	}
	return nil
}

func formatMemory(b int64) string {
	const gib, mib = 1 << 30, 1 << 20
	if b%gib == 0 {
		return fmt.Sprintf("%dGiB", b/gib)
	}
	return fmt.Sprintf("%dMiB", b/mib)
}

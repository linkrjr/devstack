package swarm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	arcaneAgentImage   = "ghcr.io/getarcaneapp/agent:latest"
	arcaneAgentName    = "arcane-agent"
	arcaneAgentDataVol = "arcane-agent-data"
	// arcaneNodeConnected is the state Arcane gives a Swarm node bound to a
	// connected agent; the others are none, pending, offline, mismatched and
	// ambiguous.
	arcaneNodeConnected = "connected"
)

// ArcaneAPI is the part of the Arcane manager's API that devstack uses, called
// with the static admin API key.
type ArcaneAPI interface {
	// EnrollmentToken creates a single-use enrollment token named name.
	EnrollmentToken(ctx context.Context, apiKey, name string) (string, error)
	// ConnectedAgents maps each agent's name (the hostname of its node) to
	// whether it is connected.
	ConnectedAgents(ctx context.Context, apiKey string) (map[string]bool, error)
	// AgentIDs returns the IDs of the agent entries named name, the ones left
	// behind by an agent that was enrolled before.
	AgentIDs(ctx context.Context, apiKey, name string) ([]string, error)
	// DeleteAgent deletes the agent entry id.
	DeleteAgent(ctx context.Context, apiKey, id string) error
	// ReconcileNodes binds each connected agent to its Swarm node, which Arcane
	// otherwise leaves for a click in its Swarm view, and returns the Swarm nodes
	// still without a connected agent.
	ReconcileNodes(ctx context.Context, apiKey string) ([]UnboundNode, error)
}

// UnboundNode is a Swarm node that Arcane reports without a connected agent.
type UnboundNode struct {
	ID    string
	State string
}

// httpArcane calls the Arcane manager over HTTP at baseURL.
type httpArcane struct{ baseURL string }

func (h httpArcane) do(ctx context.Context, method, path, apiKey string, body any) ([]byte, error) {
	var in io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		in = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, h.baseURL+"/api"+path, in)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Api-Key", apiKey)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("Arcane answered %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	return data, nil
}

func (h httpArcane) EnrollmentToken(ctx context.Context, apiKey, name string) (string, error) {
	data, err := h.do(ctx, http.MethodPost, "/enrollment-tokens", apiKey, map[string]any{"name": name, "maxUses": 1})
	if err != nil {
		return "", err
	}
	var reply struct{ Data struct{ Token string } }
	if err := json.Unmarshal(data, &reply); err != nil || reply.Data.Token == "" {
		return "", fmt.Errorf("Arcane sent no enrollment token (%v)", err)
	}
	return reply.Data.Token, nil
}

func (h httpArcane) ConnectedAgents(ctx context.Context, apiKey string) (map[string]bool, error) {
	data, err := h.do(ctx, http.MethodGet, "/agents?limit=100", apiKey, nil)
	if err != nil {
		return nil, err
	}
	var reply struct {
		Data []struct {
			Name      string
			Connected *bool
		}
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return nil, fmt.Errorf("cannot read the Arcane agent list: %w", err)
	}
	// An agent enrolled again leaves its old entry behind under the same name,
	// so a name counts as connected when any entry with it is.
	agents := map[string]bool{}
	for _, a := range reply.Data {
		// A node whose VM was recreated leaves its old agent listed, down, under
		// the same name as the new one.
		agents[a.Name] = agents[a.Name] || (a.Connected != nil && *a.Connected)
	}
	return agents, nil
}

func (h httpArcane) AgentIDs(ctx context.Context, apiKey, name string) ([]string, error) {
	data, err := h.do(ctx, http.MethodGet, "/agents?limit=100", apiKey, nil)
	if err != nil {
		return nil, err
	}
	var reply struct {
		Data []struct{ ID, Name string }
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return nil, fmt.Errorf("cannot read the Arcane agent list: %w", err)
	}
	var ids []string
	for _, a := range reply.Data {
		// Entry 0 is the manager's own Docker, never an agent.
		if a.Name == name && a.ID != "0" {
			ids = append(ids, a.ID)
		}
	}
	return ids, nil
}

func (h httpArcane) DeleteAgent(ctx context.Context, apiKey, id string) error {
	_, err := h.do(ctx, http.MethodDelete, "/agents/"+id, apiKey, nil)
	return err
}

func (h httpArcane) ReconcileNodes(ctx context.Context, apiKey string) ([]UnboundNode, error) {
	data, err := h.do(ctx, http.MethodPost, "/agents/0/swarm/nodes/agents/reconcile", apiKey, map[string]any{})
	if err != nil {
		return nil, err
	}
	var reply struct {
		Data struct {
			Results []struct {
				NodeID string
				State  string
			}
		}
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return nil, fmt.Errorf("cannot read the Arcane node binding result: %w", err)
	}
	var unbound []UnboundNode
	for _, r := range reply.Data.Results {
		if r.State != arcaneNodeConnected {
			unbound = append(unbound, UnboundNode{ID: r.NodeID, State: r.State})
		}
	}
	return unbound, nil
}

// enrollAgents enrols an agent on every node but the first manager.
func (c *Cluster) enrollAgents(ctx context.Context, login ArcaneLogin, shape Shape, timeout time.Duration, w io.Writer) error {
	return c.setUpAgents(ctx, login, shape, timeout, func(node, managerURL string) error {
		return c.enrollAgent(ctx, login, node, managerURL, w)
	})
}

// setUpAgents runs setUp on every node but the first manager, waits until all
// their agents show connected, then binds them to their Swarm nodes. setUp is
// given the node and the URL its agent reaches the manager at.
func (c *Cluster) setUpAgents(ctx context.Context, login ArcaneLogin, shape Shape, timeout time.Duration, setUp func(node, managerURL string) error) error {
	first := nodeName(roleManager, 1)
	addr, err := c.address(ctx, first)
	if err != nil {
		return arcaneError(first, "read its address", err)
	}
	var agents []string
	for _, n := range nodesOf(shape) {
		if n.name == first {
			continue
		}
		if err := setUp(n.name, "http://"+addr+":"+arcanePort); err != nil {
			return err
		}
		agents = append(agents, n.name)
	}
	if len(agents) == 0 {
		return nil
	}
	if err := c.waitAgents(ctx, login, agents, timeout); err != nil {
		return err
	}
	return c.bindNodes(ctx, login, first, timeout)
}

// bindNodes asks Arcane to bind the agents to their Swarm nodes, again until no
// node is left without a connected agent or the timeout passes. Arcane learns
// which Swarm node an agent runs on only when it probes the agent, so the first
// answer can still list a node.
func (c *Cluster) bindNodes(ctx context.Context, login ArcaneLogin, first string, timeout time.Duration) error {
	every := c.PollEvery
	if every == 0 {
		every = 5 * time.Second
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		unbound, err := c.Arcane.ReconcileNodes(ctx, login.APIKey)
		if err != nil {
			return arcaneError(first, "bind the agents to their Swarm nodes", err)
		}
		if len(unbound) == 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			names := c.swarmNodeNames(ctx, first)
			var left []string
			for _, n := range unbound {
				left = append(left, fmt.Sprintf("%s is %s", names.of(n.ID), n.State))
			}
			return arcaneError(names.of(unbound[0].ID), "bind the agents to their Swarm nodes", fmt.Errorf("after %s: %s", timeout, strings.Join(left, ", ")))
		case <-time.After(every):
		}
	}
}

// swarmNames maps Swarm node IDs to the hostname of their VM.
type swarmNames map[string]string

// of returns the VM name of the Swarm node id, or the ID when it is unknown.
func (n swarmNames) of(id string) string {
	if name := n[id]; name != "" {
		return name
	}
	return id
}

// swarmNodeNames reads the Swarm node IDs and hostnames from manager. When it
// cannot, the map is empty and errors fall back to the raw IDs.
func (c *Cluster) swarmNodeNames(ctx context.Context, manager string) swarmNames {
	names := swarmNames{}
	out, err := c.Lima(ctx, "shell", manager, "sudo", "docker", "node", "ls", "--format", "{{.ID}} {{.Hostname}}")
	if err != nil {
		return names
	}
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Fields(line); len(f) == 2 {
			names[f[0]] = f[1]
		}
	}
	return names
}

// enrollAgent starts the Arcane agent on node, enrolled with the manager at
// managerURL through a new single-use enrollment token.
func (c *Cluster) enrollAgent(ctx context.Context, login ArcaneLogin, node, managerURL string, w io.Writer) error {
	token, err := c.prepareAgent(ctx, login, node, w)
	if err != nil {
		return err
	}
	return c.runAgent(ctx, node, managerURL, token, w)
}

// prepareAgent gets what an agent on node needs before it can start, a new
// single-use enrollment token and the image, and returns the token.
func (c *Cluster) prepareAgent(ctx context.Context, login ArcaneLogin, node string, w io.Writer) (string, error) {
	token, err := c.Arcane.EnrollmentToken(ctx, login.APIKey, node)
	if err != nil {
		return "", arcaneError(node, "create an enrollment token", err)
	}
	fmt.Fprintf(w, "pulling %s on %s\n", arcaneAgentImage, node)
	if _, err := c.Lima(ctx, "shell", node, "sudo", "docker", "pull", arcaneAgentImage); err != nil {
		return "", arcaneError(node, "pull the Arcane agent image", err)
	}
	return token, nil
}

// runAgent starts the Arcane agent on node, enrolled with the manager at
// managerURL through token.
func (c *Cluster) runAgent(ctx context.Context, node, managerURL, token string, w io.Writer) error {
	// As for the manager, the token goes to docker as an env file on stdin.
	env := strings.NewReader("ARCANE_AGENT=true\n" +
		"ARCANE_MANAGER_API_URL=" + managerURL + "\n" +
		"ARCANE_AGENT_TOKEN=" + token + "\n")
	_, err := c.LimaStdin(ctx, env, "shell", node, "sudo", "docker", "run", "-d",
		"--name", arcaneAgentName, "--restart", "unless-stopped",
		"-v", "/var/run/docker.sock:/var/run/docker.sock",
		"-v", arcaneAgentDataVol+":/app/data",
		"--env-file", "/dev/stdin",
		arcaneAgentImage)
	if err != nil {
		return arcaneError(node, "start the Arcane agent", err)
	}
	fmt.Fprintf(w, "started the Arcane agent on %s\n", node)
	return nil
}

// errAgentNotConnected is what waitAgents ends with when Arcane answered but
// an agent never showed connected, as opposed to Arcane not answering.
var errAgentNotConnected = errors.New("not connected")

// waitAgents polls Arcane until every node's agent is connected, or fails
// after timeout naming the nodes whose agent is not.
func (c *Cluster) waitAgents(ctx context.Context, login ArcaneLogin, nodes []string, timeout time.Duration) error {
	every := c.PollEvery
	if every == 0 {
		every = 5 * time.Second
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	pending := nodes
	var seen string   // what the last answer showed about the pending agents
	answered := false // whether any list call got an answer
	for {
		connected, err := c.Arcane.ConnectedAgents(ctx, login.APIKey)
		if err != nil {
			seen = "last: " + err.Error()
		} else {
			answered = true
			pending, seen = nil, ""
			for _, n := range nodes {
				if connected[n] {
					continue
				}
				pending = append(pending, n)
				if _, listed := connected[n]; listed {
					seen += n + " listed but not connected, "
				} else {
					seen += n + " not listed, "
				}
			}
			if len(pending) == 0 {
				return nil
			}
			seen = strings.TrimSuffix(seen, ", ")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			var cause error = errors.New("not connected")
			if answered {
				cause = errAgentNotConnected
			}
			return arcaneError(strings.Join(pending, ", "), "connect the agent to Arcane", fmt.Errorf("%w after %s (%s)", cause, timeout, seen))
		case <-time.After(every):
		}
	}
}

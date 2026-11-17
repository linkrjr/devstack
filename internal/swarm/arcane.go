package swarm

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	arcaneImage    = "ghcr.io/getarcaneapp/manager:latest"
	arcaneUser     = "arcane"
	arcanePort     = "3552"
	arcaneName     = "arcane"
	arcaneDataVol  = "arcane-data"
	passwordLength = 24
	// ArcaneDirectURL is where manager-1's port forwarding serves Arcane on the Mac.
	ArcaneDirectURL = "http://127.0.0.1:" + arcanePort
)

// Prober checks that url answers; a nil error means it does.
type Prober func(ctx context.Context, url string) error

func httpProbe(ctx context.Context, url string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("answered %s", resp.Status)
	}
	return nil
}

// ArcaneLogin holds the secrets of a cluster's Arcane: the admin login, the
// static admin API key (used to enrol agents) and the encryption key.
type ArcaneLogin struct {
	Username      string `json:"username"`
	Password      string `json:"password"`
	APIKey        string `json:"apiKey"`
	EncryptionKey string `json:"encryptionKey"`
}

const (
	upperChars  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	lowerChars  = "abcdefghijklmnopqrstuvwxyz"
	digitChars  = "0123456789"
	symbolChars = "-_."
)

// newPassword returns a random password with at least one uppercase letter,
// lowercase letter, number and symbol, which is Arcane's default policy (12
// characters or more).
func newPassword() (string, error) {
	all := upperChars + lowerChars + digitChars + symbolChars
	pw := make([]byte, passwordLength)
	// The first four characters come one from each class; shuffling spreads them.
	for i, class := range []string{upperChars, lowerChars, digitChars, symbolChars} {
		c, err := pick(class)
		if err != nil {
			return "", err
		}
		pw[i] = c
	}
	for i := 4; i < len(pw); i++ {
		c, err := pick(all)
		if err != nil {
			return "", err
		}
		pw[i] = c
	}
	for i := len(pw) - 1; i > 0; i-- {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(i+1)))
		if err != nil {
			return "", err
		}
		j := int(n.Int64())
		pw[i], pw[j] = pw[j], pw[i]
	}
	return string(pw), nil
}

func pick(chars string) (byte, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
	if err != nil {
		return 0, err
	}
	return chars[n.Int64()], nil
}

func randomHex(bytes int) (string, error) {
	b := make([]byte, bytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func newArcaneLogin() (ArcaneLogin, error) {
	pw, err := newPassword()
	if err != nil {
		return ArcaneLogin{}, err
	}
	key, err := randomHex(16)
	if err != nil {
		return ArcaneLogin{}, err
	}
	enc, err := randomHex(24)
	if err != nil {
		return ArcaneLogin{}, err
	}
	return ArcaneLogin{Username: arcaneUser, Password: pw, APIKey: "arc_" + key, EncryptionKey: enc}, nil
}

// saveArcane writes the login owner-only under the config directory.
func (c *Cluster) saveArcane(l ArcaneLogin) error {
	data, err := json.Marshal(l)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.ArcanePath), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(c.ArcanePath, data, 0o600); err != nil {
		return err
	}
	return os.Chmod(c.ArcanePath, 0o600) // WriteFile keeps the mode of an existing file
}

func (c *Cluster) loadArcane() (ArcaneLogin, bool, error) {
	data, err := os.ReadFile(c.ArcanePath)
	if errors.Is(err, os.ErrNotExist) {
		return ArcaneLogin{}, false, nil
	}
	if err != nil {
		return ArcaneLogin{}, false, err
	}
	var l ArcaneLogin
	if err := json.Unmarshal(data, &l); err != nil {
		return ArcaneLogin{}, false, fmt.Errorf("cannot read %s: %w", c.ArcanePath, err)
	}
	return l, true, nil
}

// finishAdvice is how create says to finish an Arcane setup that failed.
const finishAdvice = "; the swarm nodes are ready: run `devstack swarm create` to finish"

// arcaneError names the node and the step that failed and says how to finish.
func arcaneError(node, step string, err error) error {
	return fmt.Errorf("cannot set up Arcane on %s, failed to %s: %w%s", node, step, err, finishAdvice)
}

// setupArcane saves a new login, then starts Arcane with it and enrols an
// agent on every other node.
func (c *Cluster) setupArcane(ctx context.Context, shape Shape, timeout time.Duration, w io.Writer) error {
	login, err := newArcaneLogin()
	if err != nil {
		return err
	}
	if err := c.saveArcane(login); err != nil {
		return err
	}
	if err := c.startArcane(ctx, login, timeout, w); err != nil {
		return err
	}
	return c.enrollAgents(ctx, login, shape, timeout, w)
}

// startArcane starts the Arcane manager container on the first manager with
// login and waits until it answers on the Mac.
func (c *Cluster) startArcane(ctx context.Context, login ArcaneLogin, timeout time.Duration, w io.Writer) error {
	first := nodeName(roleManager, 1)
	fmt.Fprintf(w, "pulling %s on %s\n", arcaneImage, first)
	if _, err := c.Lima(ctx, "shell", first, "sudo", "docker", "pull", arcaneImage); err != nil {
		return arcaneError(first, "pull the Arcane image", err)
	}
	// The secrets go to docker as an env file on stdin, not as -e arguments,
	// so they never show in the process list or in `docker inspect` args.
	env := strings.NewReader("ARCANE_DEFAULT_ADMIN_USERNAME=" + login.Username + "\n" +
		"ARCANE_DEFAULT_ADMIN_PASSWORD=" + login.Password + "\n" +
		"ARCANE_ADMIN_STATIC_API_KEY=" + login.APIKey + "\n" +
		"ARCANE_ENCRYPTION_KEY=" + login.EncryptionKey + "\n")
	_, err := c.LimaStdin(ctx, env, "shell", first, "sudo", "docker", "run", "-d",
		"--name", arcaneName, "--restart", "unless-stopped",
		"-p", arcanePort+":"+arcanePort,
		"-v", "/var/run/docker.sock:/var/run/docker.sock",
		"-v", arcaneDataVol+":/app/data",
		"--env-file", "/dev/stdin",
		arcaneImage)
	if err != nil {
		return arcaneError(first, "start the Arcane container", err)
	}
	fmt.Fprintf(w, "started Arcane on %s\n", first)
	if err := c.waitArcane(ctx, timeout); err != nil {
		return arcaneError(first, "wait for Arcane to answer", err)
	}
	return nil
}

// waitArcane polls the direct URL until Arcane answers or the timeout passes.
func (c *Cluster) waitArcane(ctx context.Context, timeout time.Duration) error {
	every := c.PollEvery
	if every == 0 {
		every = 5 * time.Second
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		err := c.Probe(ctx, ArcaneDirectURL)
		if err == nil {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-deadline.C:
			return fmt.Errorf("no answer on %s after %s (last: %v)", ArcaneDirectURL, timeout, err)
		case <-time.After(every):
		}
	}
}

// printArcane tells the user where Arcane is and how to sign in.
func (c *Cluster) printArcane(w io.Writer) error {
	login, ok, err := c.loadArcane()
	if err != nil || !ok {
		return err
	}
	fmt.Fprintf(w, "\nArcane: %s\n  username: %s\n  password: %s\n", ArcaneDirectURL, login.Username, login.Password)
	return nil
}

// containerState is the state docker reports for the container name on node
// ("running", "exited", ...), empty when there is none.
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

// volumeExists reports whether node has the docker volume name.
func (c *Cluster) volumeExists(ctx context.Context, node, name string) (bool, error) {
	out, err := c.Lima(ctx, "shell", node, "sudo", "docker", "volume", "ls", "-q", "--filter", "name=^"+name+"$")
	return strings.TrimSpace(out) == name, err
}

// repairArcane sets up whatever Arcane is missing on an existing cluster, the
// manager container and then every agent, and waits until they answer and are
// connected. A manager started on an empty data volume has forgotten its
// agents, so every one of them enrols again.
func (c *Cluster) repairArcane(ctx context.Context, shape Shape, timeout time.Duration, w io.Writer) error {
	first := nodeName(roleManager, 1)
	login, saved, err := c.loadArcane()
	if err != nil {
		return err
	}
	state, err := c.containerState(ctx, first, arcaneName)
	if err != nil {
		return arcaneError(first, "look for the Arcane container", err)
	}
	hadData, err := c.volumeExists(ctx, first, arcaneDataVol)
	if err != nil {
		return arcaneError(first, "look for the Arcane data", err)
	}
	if !saved {
		// What is on the volume is unreadable without the lost encryption key,
		// and devstack never wipes it: only a manager that never ran Arcane can
		// take a new login.
		if state != "" || hadData {
			return fmt.Errorf("cannot set up Arcane on %s: %s is missing but Arcane's data is still on it: run `devstack swarm delete` to start over", first, c.ArcanePath)
		}
		if login, err = newArcaneLogin(); err != nil {
			return err
		}
		if err := c.saveArcane(login); err != nil {
			return err
		}
	}
	switch state {
	case "":
		err = c.startArcane(ctx, login, timeout, w)
	case "running":
		if err = c.waitArcane(ctx, timeout); err != nil {
			err = arcaneError(first, "wait for Arcane to answer", err)
		}
	default:
		if _, err = c.Lima(ctx, "shell", first, "sudo", "docker", "start", arcaneName); err != nil {
			err = arcaneError(first, "start the Arcane container", err)
		} else if err = c.waitArcane(ctx, timeout); err != nil {
			err = arcaneError(first, "wait for Arcane to answer", err)
		}
	}
	if err != nil {
		return err
	}
	return c.repairAgents(ctx, login, shape, !hadData, timeout, w)
}

// enrollAgentAgain deletes the agent entries Arcane lists under node's name,
// which would stay bound to the Swarm node as offline duplicates of the new
// agent, gets a new enrollment token and the image, removes the agent container
// on node and its data, then starts a new one. No container is removed unless
// the entries could be listed and deleted and the token and image are ready.
func (c *Cluster) enrollAgentAgain(ctx context.Context, login ArcaneLogin, node, managerURL string, w io.Writer) error {
	ids, err := c.Arcane.AgentIDs(ctx, login.APIKey, node)
	if err != nil {
		return arcaneError(node, "list the Arcane agent entries", err)
	}
	for _, id := range ids {
		if err := c.Arcane.DeleteAgent(ctx, login.APIKey, id); err != nil {
			return arcaneError(node, "delete the old Arcane agent entry", err)
		}
	}
	token, err := c.prepareAgent(ctx, login, node, w)
	if err != nil {
		return err
	}
	if err := c.wipeContainer(ctx, node, arcaneAgentName, arcaneAgentDataVol); err != nil {
		return arcaneError(node, "remove the old Arcane agent", err)
	}
	return c.runAgent(ctx, node, managerURL, token, w)
}

// repairAgents makes every agent connect: it enrols again the ones that are
// missing, that the manager no longer knows (managerFresh) or that stay down
// after one grace period shared by all of them. Agents that stopped are
// started first, so they get the same wait.
func (c *Cluster) repairAgents(ctx context.Context, login ArcaneLogin, shape Shape, managerFresh bool, timeout time.Duration, w io.Writer) error {
	first := nodeName(roleManager, 1)
	again := map[string]bool{}
	var running []string
	for _, n := range nodesOf(shape) {
		if n.name == first {
			continue
		}
		state, err := c.containerState(ctx, n.name, arcaneAgentName)
		if err != nil {
			return arcaneError(n.name, "look for the Arcane agent", err)
		}
		switch state {
		case "running", "restarting":
			// A restarting agent may be crash-looping on a bad token, so it is
			// waited on like a running one and enrolled again if it stays down.
			if managerFresh {
				again[n.name] = true
			} else {
				running = append(running, n.name)
			}
		case "exited", "created":
			if managerFresh {
				again[n.name] = true
				break
			}
			if _, err := c.Lima(ctx, "shell", n.name, "sudo", "docker", "start", arcaneAgentName); err != nil {
				return arcaneError(n.name, "start the Arcane agent", err)
			}
			fmt.Fprintf(w, "started the Arcane agent on %s\n", n.name)
			running = append(running, n.name)
		default:
			again[n.name] = true
		}
	}
	down, err := c.agentsStillDown(ctx, login, running, timeout/2)
	if err != nil {
		return err
	}
	for _, n := range down {
		again[n] = true
	}
	return c.setUpAgents(ctx, login, shape, timeout, func(node, managerURL string) error {
		if again[node] {
			return c.enrollAgentAgain(ctx, login, node, managerURL, w)
		}
		return nil
	})
}

// agentsStillDown waits up to grace for the agents on nodes to connect and
// returns the ones that did not, or an error when Arcane could not be asked.
func (c *Cluster) agentsStillDown(ctx context.Context, login ArcaneLogin, nodes []string, grace time.Duration) ([]string, error) {
	if len(nodes) == 0 {
		return nil, nil
	}
	err := c.waitAgents(ctx, login, nodes, grace)
	if err == nil {
		return nil, nil
	}
	if !errors.Is(err, errAgentNotConnected) {
		return nil, err
	}
	connected, err := c.Arcane.ConnectedAgents(ctx, login.APIKey)
	if err != nil {
		return nil, arcaneError(nodes[0], "list the Arcane agents", err)
	}
	var down []string
	for _, n := range nodes {
		if !connected[n] {
			down = append(down, n)
		}
	}
	return down, nil
}

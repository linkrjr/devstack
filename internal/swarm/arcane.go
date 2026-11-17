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

// arcaneError names the node and the step that failed and says how to finish.
func arcaneError(node, step string, err error) error {
	return fmt.Errorf("cannot set up Arcane on %s, failed to %s: %w; the swarm nodes are ready: run `devstack swarm create` to finish", node, step, err)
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

// repairArcane sets up whatever Arcane is missing on an existing cluster, the
// manager container and then every agent, and waits until they answer and are
// connected. A manager started from scratch gets the saved login, and every
// agent then enrols again with it.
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
	if !saved {
		// The data on the volume is unreadable without the lost encryption key.
		if login, err = newArcaneLogin(); err != nil {
			return err
		}
		if err := c.saveArcane(login); err != nil {
			return err
		}
		if err := c.wipeContainer(ctx, first, arcaneName, arcaneDataVol); err != nil {
			return arcaneError(first, "remove the old Arcane data", err)
		}
		state = ""
	}
	fresh := state == ""
	switch {
	case fresh:
		err = c.startArcane(ctx, login, timeout, w)
	case state != "running":
		if _, err = c.Lima(ctx, "shell", first, "sudo", "docker", "start", arcaneName); err != nil {
			err = arcaneError(first, "start the Arcane container", err)
		} else if err = c.waitArcane(ctx, timeout); err != nil {
			err = arcaneError(first, "wait for Arcane to answer", err)
		}
	default:
		if err = c.waitArcane(ctx, timeout); err != nil {
			err = arcaneError(first, "wait for Arcane to answer", err)
		}
	}
	if err != nil {
		return err
	}
	return c.setUpAgents(ctx, login, shape, timeout, func(node, managerURL string) error {
		return c.repairAgent(ctx, login, node, managerURL, fresh, timeout, w)
	})
}

// enrollAgentAgain removes the agent container on node and its data, then
// enrols a new one.
func (c *Cluster) enrollAgentAgain(ctx context.Context, login ArcaneLogin, node, managerURL string, w io.Writer) error {
	if err := c.wipeContainer(ctx, node, arcaneAgentName, arcaneAgentDataVol); err != nil {
		return arcaneError(node, "remove the old Arcane agent", err)
	}
	return c.enrollAgent(ctx, login, node, managerURL, w)
}

// repairAgent enrols the agent on node again when it is missing, when the
// manager started from scratch and no longer knows it, or when it is running
// but never connects, and starts one that stopped.
func (c *Cluster) repairAgent(ctx context.Context, login ArcaneLogin, node, managerURL string, managerFresh bool, timeout time.Duration, w io.Writer) error {
	state, err := c.containerState(ctx, node, arcaneAgentName)
	if err != nil {
		return arcaneError(node, "look for the Arcane agent", err)
	}
	switch {
	case managerFresh || state == "":
		return c.enrollAgentAgain(ctx, login, node, managerURL, w)
	case state == "running":
		// One that never connects was enrolled with a token Arcane no longer
		// honours: enrol it again rather than wait on it for good.
		if err := c.waitAgents(ctx, login, []string{node}, timeout); errors.Is(err, errAgentNotConnected) {
			return c.enrollAgentAgain(ctx, login, node, managerURL, w)
		} else if err != nil {
			return err
		}
	case state != "running":
		if _, err := c.Lima(ctx, "shell", node, "sudo", "docker", "start", arcaneAgentName); err != nil {
			return arcaneError(node, "start the Arcane agent", err)
		}
		fmt.Fprintf(w, "started the Arcane agent on %s\n", node)
	}
	return nil
}

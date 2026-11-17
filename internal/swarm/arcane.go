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

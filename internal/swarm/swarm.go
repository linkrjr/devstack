// Package swarm manages a local Docker Swarm made of Lima VMs, by driving the
// limactl and docker CLIs.
package swarm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	// ContextName is the docker context that points at the first manager.
	ContextName = "devstack-swarm"
	vmPrefix    = "devstack-swarm-"
	roleManager = "manager"
	roleWorker  = "worker"
)

// Runner runs a CLI (limactl or docker) with args and returns its stdout. A
// failure carries the tool's last stderr line.
type Runner func(ctx context.Context, args ...string) (string, error)

// StdinRunner is a Runner that also pipes stdin to the command, for input that
// must not appear in its arguments.
type StdinRunner func(ctx context.Context, stdin io.Reader, args ...string) (string, error)

func execRunner(bin string) Runner {
	run := execStdinRunner(bin)
	return func(ctx context.Context, args ...string) (string, error) {
		return run(ctx, nil, args...)
	}
}

func execStdinRunner(bin string) StdinRunner {
	return func(ctx context.Context, stdin io.Reader, args ...string) (string, error) {
		var out, errb bytes.Buffer
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, &out, &errb
		if err := cmd.Run(); err != nil {
			lines := strings.Split(strings.TrimSpace(errb.String()), "\n")
			return out.String(), fmt.Errorf("%w: %s", err, lines[len(lines)-1])
		}
		return out.String(), nil
	}
}

// Cluster drives the swarm VMs. The zero value is not usable; call New.
type Cluster struct {
	Lima, Docker Runner
	// LimaStdin is Lima with a stdin; it carries the Arcane secrets to the VM.
	LimaStdin StdinRunner
	// ShapePath is the file holding the recorded node counts (see record).
	ShapePath string
	// ArcanePath is the owner-only file holding the Arcane login (see ArcaneLogin).
	ArcanePath string
	// Probe checks that Arcane answers on the Mac; New sets an HTTP GET.
	Probe Prober
	// Arcane calls the Arcane manager's API; New sets an HTTP client.
	Arcane ArcaneAPI
	// AddRoute serves the Mac's port, where Arcane answers, on the devstack
	// proxy and returns the URL; RemoveRoute takes it off; HasRoute reports a
	// route left on the proxy, so a delete can clear one an earlier delete
	// could not. Each takes the Mac's docker context to run on, empty when it
	// is not known (see localContext). Nil means no proxy route (see route.go).
	AddRoute    func(ctx context.Context, port int, dockerContext string) (string, error)
	RemoveRoute func(ctx context.Context, dockerContext string) error
	HasRoute    func(ctx context.Context, dockerContext string) bool
	// ProxyURL is where the devstack proxy serves Arcane, for status to print;
	// nil, or an error, leaves the line out.
	ProxyURL func() (string, error)
	// PollEvery is how often WaitReady polls the nodes; zero means 5s.
	PollEvery time.Duration
}

// New returns a Cluster that runs the real limactl and docker.
func New() (*Cluster, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	return &Cluster{
		Lima:       execRunner("limactl"),
		LimaStdin:  execStdinRunner("limactl"),
		Docker:     execRunner("docker"),
		ShapePath:  filepath.Join(home, ".config", "devstack", "swarm.json"),
		ArcanePath: filepath.Join(home, ".config", "devstack", "arcane.json"),
		Probe:      httpProbe,
		Arcane:     httpArcane{baseURL: ArcaneDirectURL},
	}, nil
}

// CheckLima fails with an install or upgrade hint when limactl is missing or older than 1.0.
func CheckLima(ctx context.Context) error {
	return checkLima(ctx, exec.LookPath, execRunner("limactl"))
}

var versionRe = regexp.MustCompile(`(\d+)\.\d+`)

func checkLima(ctx context.Context, lookPath func(string) (string, error), run Runner) error {
	if _, err := lookPath("limactl"); err != nil {
		return errors.New("limactl is not installed: run `brew install lima` (Lima 1.0 or newer)")
	}
	out, err := run(ctx, "--version")
	m := versionRe.FindStringSubmatch(out)
	if err != nil || m == nil {
		return fmt.Errorf("cannot read the Lima version: run `brew upgrade lima` (Lima 1.0 or newer) (%v)", err)
	}
	if major, _ := strconv.Atoi(m[1]); major < 1 {
		return fmt.Errorf("Lima %s is too old: run `brew upgrade lima` (Lima 1.0 or newer)", m[0])
	}
	return nil
}

// VM is one node VM as reported by `limactl list`.
type VM struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	CPUs   int    `json:"cpus"`
	Memory int64  `json:"memory"`
	Dir    string `json:"dir"`
}

// Running reports whether the VM is up.
func (v VM) Running() bool { return v.Status == "Running" }

// vms lists the existing devstack-swarm-* VMs, in name order.
func (c *Cluster) vms(ctx context.Context) ([]VM, error) {
	out, err := c.Lima(ctx, "list", "--json")
	if err != nil {
		return nil, fmt.Errorf("cannot list VMs: %w", err)
	}
	var vms []VM
	dec := json.NewDecoder(strings.NewReader(out)) // one JSON object per line
	for dec.More() {
		var v VM
		if err := dec.Decode(&v); err != nil {
			return nil, fmt.Errorf("cannot read VM list: %w", err)
		}
		if strings.HasPrefix(v.Name, vmPrefix) {
			vms = append(vms, v)
		}
	}
	return vms, nil
}

// Shape is the number of managers and workers the cluster should have.
type Shape struct {
	Managers int `json:"managers"`
	Workers  int `json:"workers"`
}

// record is what the recorded file holds: the node counts, whether the
// cluster has Arcane, and the Mac's docker context the Arcane route was added
// on. A file written before Arcane existed has no such field, which reads as
// false.
type record struct {
	Shape
	Arcane       bool   `json:"arcane"`
	LocalContext string `json:"localContext,omitempty"`
}

// recordCluster stores the choices made at create time. They live in a file
// under ~/.config/devstack rather than on the VMs so that status and create
// still know which nodes should exist when a VM has been deleted by hand.
// delete removes the file.
func (c *Cluster) recordCluster(r record) error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(c.ShapePath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(c.ShapePath, data, 0o644)
}

func (c *Cluster) loadRecord() (record, bool, error) {
	data, err := os.ReadFile(c.ShapePath)
	if errors.Is(err, os.ErrNotExist) {
		return record{}, false, nil
	}
	if err != nil {
		return record{}, false, err
	}
	var r record
	if err := json.Unmarshal(data, &r); err != nil {
		return record{}, false, fmt.Errorf("cannot read %s: %w", c.ShapePath, err)
	}
	return r, true, nil
}

func (c *Cluster) loadShape() (Shape, bool, error) {
	r, ok, err := c.loadRecord()
	return r.Shape, ok, err
}

func nodeName(role string, n int) string { return fmt.Sprintf("%s%s-%d", vmPrefix, role, n) }

// expected is the shape the cluster should have: the recorded one, or, when
// none is recorded, the highest numbered VM of each role.
func (c *Cluster) expected(vms []VM) (Shape, error) {
	s, ok, err := c.loadShape()
	if err != nil || ok {
		return s, err
	}
	for _, v := range vms {
		role, n, _ := strings.Cut(strings.TrimPrefix(v.Name, vmPrefix), "-")
		i, _ := strconv.Atoi(n)
		if role == roleManager {
			s.Managers = max(s.Managers, i)
		} else if role == roleWorker {
			s.Workers = max(s.Workers, i)
		}
	}
	return s, nil
}

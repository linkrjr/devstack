//go:build swarm

package cli

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Run with: go test -tags swarm -timeout 40m ./internal/cli
// Boots real Lima VMs (slow) and needs limactl and docker on the PATH. Only one
// swarm cluster can exist per machine, so it fails if a devstack-swarm VM is
// already there. It deletes every VM, the devstack-swarm context and the
// recorded node counts when it ends.

func sh(t *testing.T, name string, args ...string) string {
	t.Helper()
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func swarmVMs(t *testing.T) []string {
	t.Helper()
	return strings.Fields(sh(t, "limactl", "list", "--format", "{{.Name}}"))
}

// freshSwarm fails when swarm VMs exist, and schedules the full cleanup, which
// also makes the user's current docker context current again. It returns that
// context: the Mac's own Docker, which tests that switch contexts run on. It
// deletes the shared cluster first, so tests of both kinds can run together.
func freshSwarm(t *testing.T) string {
	t.Helper()
	dropSharedSwarm()
	original := sh(t, "docker", "context", "show")
	requireNoSwarm(t)
	t.Cleanup(func() { deleteSwarm(original) })
	return original
}

func nodeLs(t *testing.T) []string {
	t.Helper()
	out := sh(t, "docker", "--context", "devstack-swarm", "node", "ls", "--format", "{{.Hostname}} {{.Status}} {{.ManagerStatus}}")
	return strings.Split(out, "\n")
}

func countRole(rows []string, role string) int {
	n := 0
	for _, r := range rows {
		if strings.HasSuffix(r, " "+role) {
			n++
		}
	}
	return n
}

// arcaneLogin reads the password swarm create saved, and checks the file is owner-only.
func arcaneLogin(t *testing.T) (user, password string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".config", "devstack", "arcane.json")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("%s mode = %v", path, info.Mode().Perm())
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var l struct{ Username, Password string }
	if err := json.Unmarshal(data, &l); err != nil {
		t.Fatal(err)
	}
	return l.Username, l.Password
}

// arcaneGet calls Arcane's API on the direct URL with the saved static API key.
func arcaneGet(t *testing.T, path string, into any) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(home, ".config", "devstack", "arcane.json"))
	if err != nil {
		t.Fatal(err)
	}
	var l struct {
		APIKey string `json:"apiKey"`
	}
	if err := json.Unmarshal(data, &l); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1:3552/api"+path, nil)
	req.Header.Set("X-Api-Key", l.APIKey)
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		t.Fatalf("GET %s: %d %s", path, resp.StatusCode, body)
	}
	if err := json.Unmarshal(body, into); err != nil {
		t.Fatalf("GET %s: %v\n%s", path, err, body)
	}
}

func TestSwarmCreateWithNoArcaneLeavesNoArcaneBehind(t *testing.T) {
	freshSwarm(t)
	if code, _, errOut := run("swarm", "create", "--managers", "1", "--workers", "0", "--no-arcane"); code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}
	if ps := sh(t, "limactl", "shell", "devstack-swarm-manager-1", "sudo", "docker", "ps", "--format", "{{.Names}}"); ps != "" {
		t.Errorf("containers: %s", ps)
	}
	if resp, err := http.Get("http://127.0.0.1:3552/"); err == nil {
		resp.Body.Close()
		t.Error("something answers on 127.0.0.1:3552")
	}
	if home, err := os.UserHomeDir(); err == nil {
		if _, err := os.Stat(filepath.Join(home, ".config", "devstack", "arcane.json")); !os.IsNotExist(err) {
			t.Errorf("saved login: %v", err)
		}
	}
}

func TestSwarmCreateWithThreeManagersMakesAllNodesManagers(t *testing.T) {
	freshSwarm(t)
	if code, _, errOut := run("swarm", "create", "--managers", "3", "--workers", "0"); code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}
	rows := nodeLs(t)
	if len(rows) != 3 || countRole(rows, "Leader") != 1 || countRole(rows, "Reachable") != 2 {
		t.Errorf("nodes = %v", rows)
	}
	for _, r := range rows {
		if !strings.Contains(r, " Ready") {
			t.Errorf("not ready: %s", r)
		}
	}
}

func TestSwarmCreateRerunWithOtherCountsFailsAndChangesNothing(t *testing.T) {
	freshSwarm(t)
	if code, _, errOut := run("swarm", "create", "--managers", "1", "--workers", "0"); code != 0 {
		t.Fatalf("create exited %d: %s", code, errOut)
	}
	before := sh(t, "limactl", "list", "--format", "{{.Name}} {{.Status}}")
	code, _, errOut := run("swarm", "create")
	if code != 1 || !strings.Contains(errOut, "devstack swarm delete") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	if after := sh(t, "limactl", "list", "--format", "{{.Name}} {{.Status}}"); after != before {
		t.Errorf("VMs changed:\n%s\n->\n%s", before, after)
	}
}

// localContainers lists the names of the containers (running or not) on the
// Mac's docker context local that match the docker ps filter.
func localContainers(t *testing.T, local, filter string) []string {
	t.Helper()
	return strings.Fields(sh(t, "docker", "--context", local, "ps", "-a", "--filter", filter, "--format", "{{.Names}}"))
}

// viaProxy sends a request for url to the local proxy, whatever *.localhost resolves to.
func viaProxy(t *testing.T, method, rawURL, body string) (int, string) {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	port := u.Port()
	if port == "" {
		port = "80"
	}
	req, err := http.NewRequest(method, "http://127.0.0.1:"+port+u.Path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Host = u.Host
	req.Header.Set("Origin", "http://"+u.Host) // Arcane rejects a cross-origin sign-in
	req.Header.Set("Content-Type", "application/json")
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(data)
}

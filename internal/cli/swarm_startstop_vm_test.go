//go:build swarm

package cli

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

func vmStatuses(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, row := range strings.Split(sh(t, "limactl", "list", "--format", "{{.Name}} {{.Status}}"), "\n") {
		if strings.HasPrefix(row, "devstack-swarm-") {
			out = append(out, strings.Fields(row)[1])
		}
	}
	return out
}

func TestSwarmStopThenStartKeepsTheClusterAndItsServices(t *testing.T) {
	freshSwarm(t)
	if code, out, errOut := run("swarm", "create", "--workers", "1"); code != 0 {
		t.Fatalf("create exited %d: %s %s", code, out, errOut)
	}
	d := func(args ...string) string {
		return sh(t, "docker", append([]string{"--context", "devstack-swarm"}, args...)...)
	}
	d("service", "create", "--name", "web", "--replicas", "2", "nginx")

	// AC10, AC11: stop stops every VM, and stopping again is fine.
	for i := 0; i < 2; i++ {
		if code, _, errOut := run("swarm", "stop"); code != 0 {
			t.Fatalf("stop #%d exited %d: %s", i+1, code, errOut)
		}
	}
	for _, st := range vmStatuses(t) {
		if st != "Stopped" {
			t.Fatalf("statuses = %v", vmStatuses(t))
		}
	}

	// AC10, AC16: start brings every node back Ready.
	code, out, errOut := run("swarm", "start")
	t.Log(out)
	if code != 0 {
		t.Fatalf("start exited %d: %s", code, errOut)
	}
	for _, r := range nodeLs(t) {
		if !strings.Contains(r, " Ready") {
			t.Errorf("not ready: %s", r)
		}
	}
	deadline := time.Now().Add(5 * time.Minute)
	for {
		if got := d("service", "ls", "--filter", "name=web", "--format", "{{.Replicas}}"); got == "2/2" {
			break
		} else if time.Now().After(deadline) {
			t.Fatalf("replicas = %s", got)
		}
		time.Sleep(3 * time.Second)
	}
}

func TestSwarmStopThenStartBringsArcaneAndEveryAgentBackWithItsData(t *testing.T) {
	freshSwarm(t)
	global, err := config.LoadGlobal()
	if err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := run("swarm", "create"); code != 0 {
		t.Fatalf("create exited %d: %s %s", code, out, errOut)
	}
	user, password := arcaneLogin(t)

	// Something stored in Arcane before the stop: an enrollment token.
	var token struct{ Data struct{ ID string } }
	arcaneCall(t, http.MethodPost, "/enrollment-tokens", map[string]any{"name": "survives-restart", "maxUses": 1}, &token)
	if token.Data.ID == "" {
		t.Fatal("Arcane returned no enrollment token ID")
	}

	if code, _, errOut := run("swarm", "stop"); code != 0 {
		t.Fatalf("stop exited %d: %s", code, errOut)
	}
	for _, st := range vmStatuses(t) {
		if st != "Stopped" {
			t.Fatalf("statuses = %v", vmStatuses(t))
		}
	}

	// AC14: start returns once Arcane answers and every agent is connected.
	code, out, errOut := run("swarm", "start")
	t.Log(out)
	if code != 0 {
		t.Fatalf("start exited %d: %s", code, errOut)
	}
	assertArcaneSeesEveryNode(t)
	assertOneArcaneEntryPerWorker(t, "devstack-swarm-worker-1", "devstack-swarm-worker-2")

	// AC7: the route works again, and the saved login still signs in.
	arcaneURL := stack.ArcaneProxyURL(global.Proxy.Port)
	if status, _ := viaProxy(t, http.MethodGet, arcaneURL+"/", ""); status != 200 {
		t.Errorf("sign-in page: %d", status)
	}
	login, _ := json.Marshal(map[string]string{"username": user, "password": password})
	if status, reply := viaProxy(t, http.MethodPost, arcaneURL+"/api/auth/login", string(login)); status != 200 {
		t.Errorf("login %d: %s", status, reply)
	}

	// AC14: Arcane's data survived the stop and start.
	var stored struct{ Data struct{ Token string } }
	arcaneGet(t, "/enrollment-tokens/"+token.Data.ID+"/token", &stored)
	if stored.Data.Token == "" {
		t.Error("the enrollment token created before the stop is gone")
	}
}

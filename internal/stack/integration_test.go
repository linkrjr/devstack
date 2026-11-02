//go:build integration

package stack

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
)

// Run with: go test -tags integration ./internal/stack
// Needs a running Docker; pulls the catalog images and starts each service.

func TestEveryCatalogServiceBecomesHealthy(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	for _, svc := range catalog.All() {
		t.Run(svc.Name, func(t *testing.T) {
			sp := config.Resolved{Service: svc, Version: svc.Version, Values: svc.Defaults()}
			for name, port := range sp.Values.Port {
				sp.Values.Port[name] = port + 20000 // stay clear of services already running on the defaults
			}
			s := Stack{Name: "devstack-itest-" + svc.Name, run: execDocker}
			file, err := Definition(s.Name, []config.Resolved{sp})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = s.Compose(ctx, file, &bytes.Buffer{}, &bytes.Buffer{}, "down", "--volumes") })

			var out bytes.Buffer
			up, cancel := context.WithTimeout(ctx, 6*time.Minute)
			defer cancel()
			if err := s.Compose(up, file, &out, &out, "up", "--detach", "--wait", "--wait-timeout", "300"); err != nil {
				var logs bytes.Buffer
				_ = s.Compose(ctx, file, &logs, &logs, "logs", "--tail", "30")
				t.Fatalf("%v\n%s\n%s", err, out.String(), logs.String())
			}
		})
	}
}

func TestContainersAndLogsSeeARunningService(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	sp := spec(t, "redis")
	sp.Values.Port["redis"] += 20000
	s := Stack{Name: "devstack-itest-ps", run: execDocker}
	file, err := Definition(s.Name, []config.Resolved{sp})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Compose(ctx, file, &bytes.Buffer{}, &bytes.Buffer{}, "down", "--volumes") })
	if err := s.Compose(ctx, file, &bytes.Buffer{}, &bytes.Buffer{}, "up", "--detach", "--wait"); err != nil {
		t.Fatal(err)
	}

	// Neither call passes the definition: Compose must find the project by name alone.
	cs, err := s.Containers(ctx)
	if err != nil || len(cs) != 1 || cs[0] != (Container{"redis", "running", "healthy"}) {
		t.Errorf("Containers = %v, %v", cs, err)
	}
	// Logs follows forever, so stop it once the existing output has arrived.
	var out bytes.Buffer
	follow, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_ = s.Logs(follow, &out, &out, "redis")
	if !bytes.Contains(out.Bytes(), []byte("Redis")) {
		t.Errorf("Logs output = %q", out.String())
	}
}

func TestPostgresReplicaStreamsWritesToAReadOnlyReader(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	sp := spec(t, "postgres")
	sp.Replica = true
	for name, port := range sp.Values.Port {
		sp.Values.Port[name] = port + 20000
	}
	s := Stack{Name: "devstack-itest-replica", run: execDocker}
	file, err := Definition(s.Name, []config.Resolved{sp})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Compose(ctx, file, &bytes.Buffer{}, &bytes.Buffer{}, "down", "--volumes") })
	up, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	var out bytes.Buffer
	if err := s.Compose(up, file, &out, &out, "up", "--detach", "--wait", "--wait-timeout", "300"); err != nil {
		var logs bytes.Buffer
		_ = s.Compose(ctx, file, &logs, &logs, "logs", "--tail", "30")
		t.Fatalf("%v\n%s\n%s", err, out.String(), logs.String())
	}

	psql := func(container, sql string) (string, error) {
		var o bytes.Buffer
		err := s.Compose(ctx, nil, &o, &o, "exec", "-T", container, "psql", "-U", "postgres", "-tAc", sql)
		return strings.TrimSpace(o.String()), err
	}
	if out, err := psql("postgres", "create table t(v int); insert into t values (42)"); err != nil {
		t.Fatalf("write to the writer: %v: %s", err, out)
	}
	var got string
	for i := 0; i < 20 && got != "42"; i++ { // replication is asynchronous
		got, _ = psql("postgres-reader", "select v from t")
		time.Sleep(500 * time.Millisecond)
	}
	if got != "42" {
		t.Errorf("reader returned %q, want the row written to the writer", got)
	}
	if out, err := psql("postgres-reader", "insert into t values (1)"); err == nil || !strings.Contains(out, "read-only") {
		t.Errorf("write to the reader = %q, %v; want a read-only transaction error", out, err)
	}
}

// sendBeatsEvent writes one event as a Lumberjack v2 frame and waits for the acknowledgement.
func sendBeatsEvent(t *testing.T, addr, message string) {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
	payload := fmt.Sprintf(`{"message":%q}`, message)
	var frame bytes.Buffer
	frame.WriteString("2W")
	_ = binary.Write(&frame, binary.BigEndian, uint32(1)) // window size
	frame.WriteString("2J")
	_ = binary.Write(&frame, binary.BigEndian, uint32(1)) // sequence number
	_ = binary.Write(&frame, binary.BigEndian, uint32(len(payload)))
	frame.WriteString(payload)
	if _, err := conn.Write(frame.Bytes()); err != nil {
		t.Fatal(err)
	}
	ack := make([]byte, 6)
	if _, err := io.ReadFull(conn, ack); err != nil || string(ack[:2]) != "2A" {
		t.Fatalf("beats ack = %q, %v", ack, err)
	}
}

func TestLogstashForwardsABeatsEventToElasticsearchAndTheLogs(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	sp := spec(t, "elk")
	for name, port := range sp.Values.Port {
		sp.Values.Port[name] = port + 20000
	}
	s := Stack{Name: "devstack-itest-elk-forward", run: execDocker}
	file, err := Definition(s.Name, []config.Resolved{sp})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Compose(ctx, file, &bytes.Buffer{}, &bytes.Buffer{}, "down", "--volumes") })
	var out bytes.Buffer
	up, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	if err := s.Compose(up, file, &out, &out, "up", "--detach", "--wait", "--wait-timeout", "300"); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}

	marker := fmt.Sprintf("devstackmarker%d", time.Now().UnixNano())
	sendBeatsEvent(t, fmt.Sprintf("127.0.0.1:%d", sp.Values.Port["logstash"]), marker)

	search := fmt.Sprintf("http://127.0.0.1:%d/_search?q=message:%s", sp.Values.Port["elasticsearch"], marker)
	deadline := time.Now().Add(60 * time.Second)
	inElasticsearch, inLogs := false, false
	for time.Now().Before(deadline) && !(inElasticsearch && inLogs) {
		time.Sleep(2 * time.Second)
		if req, err := http.NewRequest(http.MethodGet, search, nil); err == nil {
			req.SetBasicAuth("elastic", sp.Values.Cred["password"])
			if resp, err := http.DefaultClient.Do(req); err == nil {
				body, _ := io.ReadAll(resp.Body)
				resp.Body.Close()
				inElasticsearch = strings.Contains(string(body), `"value":1`)
			}
		}
		var logs bytes.Buffer
		_ = s.Compose(ctx, file, &logs, &logs, "logs", "--no-color", "logstash")
		inLogs = strings.Contains(logs.String(), marker)
	}
	if !inElasticsearch {
		t.Errorf("event %s was not found in Elasticsearch", marker)
	}
	if !inLogs {
		t.Errorf("event %s was not printed in the logstash logs", marker)
	}
}

func TestUpPullsOllamaModelsOnceAndKeepsThemAcrossDown(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	const tiny = "all-minilm" // ~45 MB; needs network access to the Ollama registry
	var svc catalog.Service
	for _, c := range catalog.All() {
		if c.Name == "ollama" {
			svc = c
		}
	}
	sp := config.Resolved{Service: svc, Version: svc.Version, Values: svc.Defaults()}
	sp.Values.Port["api"] += 20000
	sp.Values.Models = []string{tiny}
	s := Stack{Name: "devstack-itest-ollama-models", run: execDocker}
	file, err := Definition(s.Name, []config.Resolved{sp})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Compose(ctx, file, &bytes.Buffer{}, &bytes.Buffer{}, "down", "--volumes") })

	var first bytes.Buffer
	if err := s.Up(ctx, []config.Resolved{sp}, 5*time.Minute, &first); err != nil {
		t.Fatalf("%v\n%s", err, first.String())
	}
	if !strings.Contains(first.String(), "pulling "+tiny) {
		t.Errorf("first up did not pull the model:\n%s", first.String())
	}
	resp, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/api/tags", sp.Values.Port["api"]))
	if err != nil {
		t.Fatal(err)
	}
	tags, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if !strings.Contains(string(tags), tiny) {
		t.Errorf("model %s not served by the API: %s", tiny, tags)
	}

	// Down without --volumes keeps the model; the next up must not download it again.
	if err := s.Down(ctx, false, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	var second bytes.Buffer
	if err := s.Up(ctx, []config.Resolved{sp}, 5*time.Minute, &second); err != nil {
		t.Fatalf("%v\n%s", err, second.String())
	}
	if strings.Contains(second.String(), "pulling "+tiny) || !strings.Contains(second.String(), tiny+" ready") {
		t.Errorf("second up downloaded the model again:\n%s", second.String())
	}

	// A model that does not exist fails up, names the model, and leaves the server running.
	sp.Values.Models = []string{"devstack-no-such-model"}
	err = s.Up(ctx, []config.Resolved{sp}, 5*time.Minute, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "devstack-no-such-model") {
		t.Fatalf("error = %v, want the missing model named", err)
	}
	cs, err := s.Containers(ctx)
	if err != nil || len(cs) != 1 || cs[0].State != "running" {
		t.Errorf("containers after the failed pull = %v, %v", cs, err)
	}
}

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
	"net/http/cookiejar"
	"net/url"
	"regexp"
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
			sp.Expose("itest-"+svc.Name, 80)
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
	if err != nil || len(cs) != 1 || cs[0] != (Container{"redis", "running", "healthy", 0}) {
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

// mysqlStack returns a Stack for project whose mysql ports are shifted away
// from the defaults, plus a function that brings it up as a single node or with a
// replica (reusing the same volumes) and a function that runs SQL in a named
// container (mysql or mysql-reader) as root. The project is removed with its
// volumes when the test ends.
func mysqlStack(t *testing.T, project string) (Stack, func(replica bool) []byte, func(container, sql string) (string, error)) {
	t.Helper()
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	s := Stack{Name: project, run: execDocker}
	var file []byte
	t.Cleanup(func() {
		if file != nil {
			_ = s.Compose(ctx, file, &bytes.Buffer{}, &bytes.Buffer{}, "down", "--volumes")
		}
	})
	up := func(replica bool) []byte {
		t.Helper()
		sp := spec(t, "mysql")
		sp.Replica = replica
		for name, port := range sp.Values.Port {
			sp.Values.Port[name] = port + 20000
		}
		f, err := Definition(s.Name, []config.Resolved{sp})
		if err != nil {
			t.Fatal(err)
		}
		file = f
		c, cancel := context.WithTimeout(ctx, 6*time.Minute)
		defer cancel()
		var out bytes.Buffer
		if err := s.Compose(c, file, &out, &out, "up", "--detach", "--wait", "--wait-timeout", "300"); err != nil {
			var logs bytes.Buffer
			_ = s.Compose(ctx, file, &logs, &logs, "logs", "--tail", "30")
			t.Fatalf("%v\n%s\n%s", err, out.String(), logs.String())
		}
		return file
	}
	sql := func(container, q string) (string, error) {
		var o bytes.Buffer
		err := s.Compose(ctx, nil, &o, &o, "exec", "-T", "-e", "MYSQL_PWD=mysql", container, "mysql", "-uroot", "-N", "-e", q)
		return strings.TrimSpace(o.String()), err
	}
	return s, up, sql
}

// startMySQLReplica brings up a replicating mysql and returns a function that
// runs SQL in the named container (mysql or mysql-reader) as root.
func startMySQLReplica(t *testing.T, project string) (Stack, []byte, func(container, sql string) (string, error)) {
	t.Helper()
	s, up, sql := mysqlStack(t, project)
	return s, up(true), sql
}

// eventually polls sql on container until it returns want or ~90s pass.
func eventually(sql func(string, string) (string, error), container, q, want string) string {
	var got string
	for i := 0; i < 180 && got != want; i++ {
		got, _ = sql(container, q)
		time.Sleep(500 * time.Millisecond)
	}
	return got
}

func TestMySQLReplicaStreamsWritesToAReadOnlyReader(t *testing.T) {
	_, _, sql := startMySQLReplica(t, "devstack-itest-mysql-replica")
	if out, err := sql("mysql", "create table devstack.t(v int); insert into devstack.t values (42)"); err != nil {
		t.Fatalf("write to the writer: %v: %s", err, out)
	}
	if got := eventually(sql, "mysql-reader", "select v from devstack.t", "42"); got != "42" {
		t.Errorf("reader returned %q, want the row written to the writer", got)
	}
	if out, err := sql("mysql-reader", "insert into devstack.t values (1)"); err == nil || !strings.Contains(out, "read-only") {
		t.Errorf("write to the reader = %q, %v; want a read-only error", out, err)
	}
}

func TestMySQLReaderReplicatesAgainWhenRestartedWithNoReplicationConfigured(t *testing.T) {
	s, file, sql := startMySQLReplica(t, "devstack-itest-mysql-restart")
	// What an interrupted first start leaves behind: a reader that was never pointed at the writer.
	if out, err := sql("mysql-reader", "stop replica; reset replica all"); err != nil {
		t.Fatalf("unconfigure the reader: %v: %s", err, out)
	}
	if err := s.Compose(context.Background(), file, &bytes.Buffer{}, &bytes.Buffer{}, "restart", "mysql-reader"); err != nil {
		t.Fatal(err)
	}
	if out, err := sql("mysql", "create table devstack.after(v int); insert into devstack.after values (7)"); err != nil {
		t.Fatalf("write to the writer: %v: %s", err, out)
	}
	if got := eventually(sql, "mysql-reader", "select v from devstack.after", "7"); got != "7" {
		t.Errorf("reader returned %q, want the row written to the writer after the restart", got)
	}
}

func TestMySQLReaderReplicatesAgainAfterDownAndUpKeepingTheData(t *testing.T) {
	s, up, sql := mysqlStack(t, "devstack-itest-mysql-downup")
	file := up(true)
	if out, err := sql("mysql", "create table devstack.t(v int); insert into devstack.t values (1)"); err != nil {
		t.Fatalf("write to the writer: %v: %s", err, out)
	}
	if err := s.Compose(context.Background(), file, &bytes.Buffer{}, &bytes.Buffer{}, "down"); err != nil {
		t.Fatal(err)
	}
	up(true)
	if out, err := sql("mysql", "insert into devstack.t values (2)"); err != nil {
		t.Fatalf("write to the writer: %v: %s", err, out)
	}
	if got := eventually(sql, "mysql-reader", "select group_concat(v order by v) from devstack.t", "1,2"); got != "1,2" {
		t.Errorf("reader returned %q, want the rows from before and after down/up", got)
	}
}

func TestMySQLReaderCopiesTheDataOfASingleNodeWriterThatReplicationIsTurnedOnFor(t *testing.T) {
	s, up, sql := mysqlStack(t, "devstack-itest-mysql-toggle")
	file := up(false)
	if out, err := sql("mysql", "create table devstack.old(v int); insert into devstack.old values (1); "+
		"create database `my db`; create table `my db`.t(v int); insert into `my db`.t values (5); "+
		"create database `-x`; create table `-x`.t(v int); insert into `-x`.t values (6)"); err != nil {
		t.Fatalf("write to the single node: %v: %s", err, out)
	}
	if err := s.Compose(context.Background(), file, &bytes.Buffer{}, &bytes.Buffer{}, "down"); err != nil {
		t.Fatal(err)
	}
	up(true)
	if got := eventually(sql, "mysql-reader", "select v from devstack.old", "1"); got != "1" {
		t.Fatalf("reader returned %q, want the row the writer had before replication", got)
	}
	if got := eventually(sql, "mysql-reader", "select concat((select v from `my db`.t), (select v from `-x`.t))", "56"); got != "56" {
		t.Fatalf("reader returned %q, want the rows of databases whose names need quoting", got)
	}
	if out, err := sql("mysql", "insert into devstack.old values (2)"); err != nil {
		t.Fatalf("write to the writer: %v: %s", err, out)
	}
	if got := eventually(sql, "mysql-reader", "select group_concat(v order by v) from devstack.old", "1,2"); got != "1,2" {
		t.Errorf("reader returned %q, want the old row and the one written after replication started", got)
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

	// Elasticsearch publishes no host port (the proxy serves it), so search from inside.
	search := fmt.Sprintf("http://localhost:9200/_search?q=message:%s", marker)
	deadline := time.Now().Add(60 * time.Second)
	inElasticsearch, inLogs := false, false
	for time.Now().Before(deadline) && !(inElasticsearch && inLogs) {
		time.Sleep(2 * time.Second)
		var body bytes.Buffer
		if s.Compose(ctx, nil, &body, io.Discard, "exec", "-T", "elasticsearch", "curl", "-fs", "-u", "elastic:"+sp.Values.Cred["password"], search) == nil {
			inElasticsearch = strings.Contains(body.String(), `"value":1`)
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
	sp := spec(t, "ollama")
	sp.Expose("itest-ollama-models", 80)
	sp.Values.Models = []string{tiny}
	s := Stack{Name: "devstack-itest-ollama-models", Host: "itest-ollama-models", run: execDocker}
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
	// Served through the proxy, which picks up new containers within a few seconds.
	var models []Model
	for i := 0; i < 10 && len(models) == 0; i++ {
		time.Sleep(time.Second)
		models, err = s.Models(ctx, sp)
	}
	if err != nil || len(models) == 0 || !strings.HasPrefix(models[0].Name, tiny) {
		t.Errorf("model %s not served by the API: %v, %v", tiny, models, err)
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

func TestContainersResolveHostDockerInternalAndKafkaServesTheHostAndTheStackNetwork(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	sp := spec(t, "kafka")
	sp.Values.Port["broker"] += 20000
	s := Stack{Name: "devstack-itest-kafka-net", run: execDocker}
	file, err := Definition(s.Name, []config.Resolved{sp})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Compose(ctx, file, &bytes.Buffer{}, &bytes.Buffer{}, "down", "--volumes") })
	up, cancel := context.WithTimeout(ctx, 6*time.Minute)
	defer cancel()
	var out bytes.Buffer
	if err := s.Compose(up, file, &out, &out, "up", "--detach", "--wait", "--wait-timeout", "300"); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}

	var o bytes.Buffer
	if err := s.Compose(ctx, nil, &o, &o, "exec", "-T", "kafka", "getent", "hosts", "host.docker.internal"); err != nil {
		t.Errorf("host.docker.internal does not resolve in a devstack container: %v: %s", err, o.String())
	}

	// From a second container on the stack network, through the in-network listener.
	o.Reset()
	if err := s.Compose(ctx, file, &o, &o, "run", "--rm", "--no-deps", "-T", "--entrypoint", "/opt/kafka/bin/kafka-broker-api-versions.sh",
		"kafka", "--bootstrap-server", fmt.Sprintf("kafka:%d", sp.Service.InternalPorts["broker"])); err != nil {
		t.Errorf("kafka not reachable at kafka:19092 from the stack network: %v: %s", err, o.String())
	}

	// From the host, through the published port.
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", sp.Values.Port["broker"]), 5*time.Second)
	if err != nil {
		t.Fatalf("kafka not reachable from the host: %v", err)
	}
	conn.Close()
}

func TestSettingsReadBackWhatTheContainersWereStartedWith(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	sp := spec(t, "redis")
	sp.Values.Port["redis"] = 26391
	s := Stack{Name: "devstack-itest-settings", run: execDocker}
	file, err := Definition(s.Name, []config.Resolved{sp})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Compose(ctx, file, &bytes.Buffer{}, &bytes.Buffer{}, "down", "--volumes") })
	if err := s.Compose(ctx, file, &bytes.Buffer{}, &bytes.Buffer{}, "up", "--detach", "--wait"); err != nil {
		t.Fatal(err)
	}

	got, err := s.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st := got["redis"]; st.Version != sp.Version || st.Ports["redis"] != 26391 {
		t.Errorf("Settings = %+v, want version %s and redis port 26391", got, sp.Version)
	}
}

// viaProxy GETs path from host through the proxy on port 80, retrying while
// the proxy picks the route up.
func viaProxy(t *testing.T, host, path string) (int, string) {
	t.Helper()
	var code int
	var body []byte
	for i := 0; i < 15; i++ {
		req, _ := http.NewRequest(http.MethodGet, "http://127.0.0.1"+path, nil)
		req.Host = host
		// A fresh connection each time: the proxy may have been recreated by an earlier test.
		client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
		if resp, err := client.Do(req); err == nil {
			body, _ = io.ReadAll(resp.Body)
			resp.Body.Close()
			if code = resp.StatusCode; code != http.StatusNotFound {
				break
			}
		}
		time.Sleep(time.Second)
	}
	return code, string(body)
}

func TestFlociRunsEachCloudInTwoRegionsBehindTheProxy(t *testing.T) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	health := map[string]string{"aws": "/_floci/init", "gcp": "/_floci-gcp/health", "azure": "/_floci/health"}
	for _, cloud := range catalog.CloudNames() {
		t.Run(cloud, func(t *testing.T) {
			project := "itest-floci-" + cloud
			sp := spec(t, "floci")
			sp.SetFloci(cloud, nil, true)
			sp.Expose(project, 80)
			s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
			t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
			var out bytes.Buffer
			if err := s.Up(ctx, []config.Resolved{sp}, 3*time.Minute, &out); err != nil {
				t.Fatalf("%v\n%s", err, out.String())
			}
			for _, region := range sp.Service.Regions {
				host := region + ".floci." + project + ".localhost"
				if code, body := viaProxy(t, host, health[cloud]); code != http.StatusOK {
					t.Errorf("%s: %d %s", host, code, body)
				}
			}
		})
	}
}

func TestSupersetAdminLogsInThroughTheProxyAndKeepsTheSession(t *testing.T) {
	sp := spec(t, "superset")
	testSupersetStack(t, "itest-superset", sp)
}

func TestSupersetWithPostgresMetadataLogsInAndKeepsItsDataAcrossDownAndUp(t *testing.T) {
	sp := spec(t, "superset")
	sp.Database = "postgres"
	testSupersetStack(t, "itest-superset-pg", spec(t, "postgres"), sp)
}

// testSupersetStack brings specs up as project and checks the superset in them:
// its local image has both drivers, the admin logs in through the proxy and
// the data survives down and up.
func testSupersetStack(t *testing.T, project string, specs ...config.Resolved) {
	ctx := context.Background()
	if err := CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	for i := range specs {
		specs[i].Expose(project, 80)
	}
	s := Stack{Name: "devstack-" + project, Host: project, run: execDocker}
	t.Cleanup(func() { _ = s.Down(ctx, true, io.Discard, io.Discard) })
	up := func() {
		t.Helper()
		var out bytes.Buffer
		if err := s.Up(ctx, specs, 5*time.Minute, &out); err != nil {
			t.Fatalf("%v\n%s", err, out.String())
		}
	}
	up()

	t.Run("imports the MySQL and postgres drivers in the local image", func(t *testing.T) {
		var out bytes.Buffer
		const script = "import pymysql, psycopg2; from sqlalchemy import create_engine as e; e('mysql+pymysql://u:p@h/d'); e('postgresql+psycopg2://u:p@h/d')"
		if err := s.Compose(ctx, nil, &out, &out, "exec", "-T", "superset", "python", "-c", script); err != nil {
			t.Errorf("%v\n%s", err, out.String())
		}
	})

	host := "superset." + project + ".localhost"
	// Redirects stay unfollowed so their Location can be checked.
	newClient := func() *http.Client {
		jar, _ := cookiejar.New(nil)
		return &http.Client{Jar: jar, Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	// request sends to the proxy as the given Host (which may carry a port).
	request := func(client *http.Client, host, method, path string, form url.Values) (*http.Response, string) {
		t.Helper()
		var body io.Reader
		if form != nil {
			body = strings.NewReader(form.Encode())
		}
		req, _ := http.NewRequest(method, "http://127.0.0.1"+path, body)
		req.Host = host
		if form != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp, string(b)
	}
	login := func(client *http.Client) {
		t.Helper()
		resp, page := request(client, host, http.MethodGet, "/login/", nil)
		token := regexp.MustCompile(`name="csrf_token"[^>]*value="([^"]+)"`).FindStringSubmatch(page)
		if resp.StatusCode != http.StatusOK || token == nil {
			t.Fatalf("login page: %d, csrf token found = %v", resp.StatusCode, token != nil)
		}
		resp, _ = request(client, host, http.MethodPost, "/login/", url.Values{"username": {"admin"}, "password": {"admin"}, "csrf_token": {token[1]}})
		if loc := resp.Header.Get("Location"); resp.StatusCode != http.StatusFound || strings.Contains(loc, "8088") || strings.Contains(loc, "/login") {
			t.Fatalf("login: %d, Location %q", resp.StatusCode, loc)
		}
	}

	client := newClient()
	login(client)
	if resp, _ := request(client, host, http.MethodGet, "/superset/welcome/", nil); resp.StatusCode != http.StatusOK {
		t.Errorf("welcome after login: %d (Location %q), want the session kept", resp.StatusCode, resp.Header.Get("Location"))
	}

	t.Run("keeps a non-80 proxy port in redirects", func(t *testing.T) {
		// Werkzeug answers a missing trailing slash with an absolute Location built from the Host it sees.
		resp, _ := request(newClient(), host+":8080", http.MethodGet, "/login", nil)
		if loc := resp.Header.Get("Location"); resp.StatusCode/100 != 3 || loc != "http://"+host+":8080/login/" {
			t.Errorf("status %d, Location %q; want http://%s:8080/login/", resp.StatusCode, loc, host)
		}
	})

	t.Run("keeps the admin and its data across down and up without volumes", func(t *testing.T) {
		if err := s.Down(ctx, false, io.Discard, io.Discard); err != nil {
			t.Fatal(err)
		}
		up() // the second superset-init must succeed on the existing metadata
		login(newClient())
	})
}

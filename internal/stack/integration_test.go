//go:build integration

package stack

import (
	"bytes"
	"context"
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
	svc := catalog.All()[2] // redis
	sp := config.Resolved{Service: svc, Version: svc.Version, Values: svc.Defaults()}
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
	svc := catalog.All()[1] // postgres
	sp := config.Resolved{Service: svc, Version: svc.Version, Values: svc.Defaults(), Replica: true}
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

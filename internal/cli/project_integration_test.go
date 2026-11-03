//go:build integration

package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// Run with: go test -tags integration ./internal/cli
// Needs a running Docker; starts redis and kafka under a stack of its own.

func TestAppContainerFromProjectComposeReachesEveryRunningService(t *testing.T) {
	ctx := context.Background()
	if err := stack.CheckDocker(ctx); err != nil {
		t.Skip(err)
	}
	dir := t.TempDir()
	t.Chdir(dir)
	var specs []config.Resolved
	for _, svc := range catalog.All() {
		if svc.Name != "redis" && svc.Name != "kafka" {
			continue
		}
		sp := config.Resolved{Service: svc, Version: svc.Version, Values: svc.Defaults()}
		for name, port := range sp.Values.Port {
			sp.Values.Port[name] = port + 21000 // stay clear of services already running on the defaults
		}
		specs = append(specs, sp)
	}
	s := stack.ForDir(dir)
	file, err := stack.Definition(s.Name, specs)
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

	var yaml bytes.Buffer
	if err := projectCompose(&yaml); err != nil {
		t.Fatal(err)
	}
	app := t.TempDir()
	// The app dials each service as its URLs name it and checks the host name resolves.
	dockerfile := "FROM busybox:1.37\nCMD nc -z redis 6379 && nc -z kafka 19092 && grep -q host.docker.internal /etc/hosts && echo \"$KAFKA_BROKERS $REDIS_URL\"\n"
	for name, body := range map[string][]byte{"Dockerfile": []byte(dockerfile), "compose.yaml": yaml.Bytes()} {
		if err := os.WriteFile(filepath.Join(app, name), body, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.CommandContext(ctx, "docker", "compose", "-p", s.Name+"-app", "run", "--rm", "--build", "app")
	cmd.Dir = app
	got, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("app container could not reach the services: %v\n%s\n%s", err, got, yaml.String())
	}
	if !bytes.Contains(got, []byte("kafka:19092 redis://redis:6379")) {
		t.Errorf("app output = %q", got)
	}
}

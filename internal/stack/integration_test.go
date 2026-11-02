//go:build integration

package stack

import (
	"bytes"
	"context"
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

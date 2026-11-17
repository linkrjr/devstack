package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// TestMain keeps the tests away from the user's own ~/.config/devstack.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "devstack-global-")
	if err != nil {
		panic(err)
	}
	config.GlobalPath = func() (string, error) { return filepath.Join(dir, "config.yaml"), nil }
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

// label is the current folder's label in proxy hostnames.
func label(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	return stack.ProxyLabel(dir)
}

//go:build swarm

package cli

import (
	"strings"
	"testing"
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

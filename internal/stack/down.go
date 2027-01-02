package stack

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/linkrjr/devstack/internal/config"
)

// Down removes the project's containers (running or stopped) and its network.
// With volumes it also deletes the project's data volumes. Compose finds
// everything by project label, so no definition is needed.
func (s Stack) Down(ctx context.Context, volumes bool, stdout, stderr io.Writer) error {
	var ids bytes.Buffer
	if err := s.Compose(ctx, nil, &ids, stderr, "ps", "-aq"); err != nil {
		return err
	}
	// Volumes outlive their containers, so --volumes must still run with none left.
	if strings.TrimSpace(ids.String()) == "" && !volumes {
		fmt.Fprintln(stdout, "Nothing running for this project.")
		return nil
	}
	args := []string{"down"}
	kept := "data kept"
	if volumes {
		args, kept = append(args, "--volumes"), "data deleted"
	}
	// Compose cannot remove a network the proxy is still attached to.
	s.detachProxy(ctx)
	if err := s.Compose(ctx, nil, io.Discard, stderr, args...); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Stopped and removed this project's services (%s).\n", kept)
	// The shared project goes once no project has containers; a failure here leaves this
	// project's services removed all the same.
	global, err := config.LoadGlobal()
	if err == nil {
		err = s.SyncShared(ctx, global.Proxy.Port)
	}
	if err != nil {
		fmt.Fprintf(stderr, "devstack: warning: cannot update the devstack proxy: %v\n", err)
	}
	return nil
}

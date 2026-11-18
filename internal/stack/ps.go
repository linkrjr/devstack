package stack

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// Container is one container of the project as reported by `compose ps`.
// Service is the Compose service name (a catalog container name), State is
// Docker's ("running", "exited", ...) and Health is "healthy", "unhealthy",
// "starting" or "" when the container has no health check result. ExitCode
// is the exit status of a container that has exited.
type Container struct {
	Service  string `json:"Service"`
	State    string `json:"State"`
	Health   string `json:"Health"`
	ExitCode int    `json:"ExitCode"`
}

// Containers lists every container of the project, stopped ones included.
func (s Stack) Containers(ctx context.Context) ([]Container, error) {
	var out, errb bytes.Buffer
	if err := s.Compose(ctx, nil, &out, &errb, "ps", "-a", "--format", "json"); err != nil {
		return nil, fmt.Errorf("cannot list containers: %w: %s", err, strings.TrimSpace(errb.String()))
	}
	// ponytail: one JSON object per line (Compose 2.21+); older Compose printed an array.
	var cs []Container
	dec := json.NewDecoder(&out)
	for {
		var c Container
		if err := dec.Decode(&c); errors.Is(err, io.EOF) {
			return cs, nil
		} else if err != nil {
			return nil, fmt.Errorf("cannot read container list: %w", err)
		}
		cs = append(cs, c)
	}
}

// Logs follows the logs of the named Compose services, or of the whole
// project when none are named, until interrupted.
func (s Stack) Logs(ctx context.Context, stdout, stderr io.Writer, services ...string) error {
	return s.Compose(ctx, nil, stdout, stderr, append([]string{"logs", "--follow"}, services...)...)
}

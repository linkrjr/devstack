package cli

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/linkrjr/infrastructure/internal/swarm"
)

// swarmCluster is the part of swarm.Cluster the commands use.
type swarmCluster interface {
	Status(ctx context.Context, w io.Writer) error
	Delete(ctx context.Context, w io.Writer) error
}

// Swapped in tests.
var (
	checkLima = swarm.CheckLima
	newSwarm  = func() (swarmCluster, error) { return swarm.New() }
)

const swarmUsage = "usage: devstack swarm create|start|stop|status|delete"

// swarmCommand runs `devstack swarm <subcommand>`. Lima is checked before
// anything else; the local Docker daemon is not needed (see Run).
func swarmCommand(args []string, stdout io.Writer) error {
	if err := checkLima(context.Background()); err != nil {
		return err
	}
	if len(args) == 0 {
		return errors.New(swarmUsage)
	}
	sub := args[0]
	switch sub {
	case "create", "start", "stop":
		return fmt.Errorf("swarm %s is not implemented yet", sub)
	case "status", "delete":
	default:
		return fmt.Errorf("unknown swarm command %q\n%s", sub, swarmUsage)
	}
	cluster, err := newSwarm()
	if err != nil {
		return err
	}
	if sub == "status" {
		return cluster.Status(context.Background(), stdout)
	}
	return cluster.Delete(context.Background(), stdout)
}

package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/linkrjr/infrastructure/internal/stack"
	"github.com/linkrjr/infrastructure/internal/swarm"
)

// swarmCluster is the part of swarm.Cluster the commands use.
type swarmCluster interface {
	Status(ctx context.Context, w io.Writer) error
	Delete(ctx context.Context, w io.Writer) error
	Create(ctx context.Context, o swarm.Options, w io.Writer) error
	Start(ctx context.Context, timeout time.Duration, w io.Writer) error
	Stop(ctx context.Context, w io.Writer) error
}

// Swapped in tests.
var (
	checkLima = swarm.CheckLima
	newSwarm  = realSwarm
)

// realSwarm is the cluster that serves Arcane on the devstack proxy.
func realSwarm() (swarmCluster, error) {
	c, err := swarm.New()
	if err != nil {
		return nil, err
	}
	c.AddRoute, c.RemoveRoute, c.HasRoute = stack.AddArcaneRoute, stack.RemoveArcaneRoute, stack.ArcaneRouteExists
	c.ProxyURL = stack.ConfiguredArcaneProxyURL
	return c, nil
}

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
	case "status", "delete", "create", "start", "stop":
	default:
		return fmt.Errorf("unknown swarm command %q\n%s", sub, swarmUsage)
	}
	cluster, err := newSwarm()
	if err != nil {
		return err
	}
	switch sub {
	case "status":
		return cluster.Status(context.Background(), stdout)
	case "start":
		timeout, err := parseStartFlags(args[1:])
		if err != nil {
			return err
		}
		return cluster.Start(context.Background(), timeout, stdout)
	case "stop":
		return cluster.Stop(context.Background(), stdout)
	case "create":
		o, err := parseCreateFlags(args[1:])
		if err != nil {
			return err
		}
		return cluster.Create(context.Background(), o, stdout)
	}
	return cluster.Delete(context.Background(), stdout)
}

const createUsage = "usage: devstack swarm create [--managers 1|3|5] [--workers 0-5] [--cpus N] [--memory SIZE] [--disk SIZE] [--timeout DURATION] [--no-arcane]"

func parseCreateFlags(args []string) (swarm.Options, error) {
	fs := flag.NewFlagSet("swarm create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o swarm.Options
	fs.IntVar(&o.Managers, "managers", 1, "")
	fs.IntVar(&o.Workers, "workers", 2, "")
	fs.IntVar(&o.CPUs, "cpus", 2, "")
	fs.StringVar(&o.Memory, "memory", "2GiB", "")
	fs.StringVar(&o.Disk, "disk", "20GiB", "")
	fs.DurationVar(&o.Timeout, "timeout", 10*time.Minute, "")
	fs.BoolVar(&o.NoArcane, "no-arcane", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return o, errors.New(createUsage)
	}
	return o, nil
}

const startUsage = "usage: devstack swarm start [--timeout DURATION]"

func parseStartFlags(args []string) (time.Duration, error) {
	fs := flag.NewFlagSet("swarm start", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	timeout := fs.Duration("timeout", 10*time.Minute, "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return 0, errors.New(startUsage)
	}
	return *timeout, nil
}

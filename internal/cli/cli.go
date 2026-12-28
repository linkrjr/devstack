// Package cli dispatches devstack subcommands.
package cli

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

type command func(args []string, stdout io.Writer) error

// commands is the dispatch table; a new subcommand is added here.
var commands = map[string]command{
	"list":    list,
	"up":      up,
	"down":    down,
	"status":  status,
	"env":     env,
	"logs":    logs,
	"ollama":  ollama,
	"config":  configCommand,
	"project": project,
	"swarm":   swarmCommand,
}

// shortcuts maps each top-level shortcut to its full command name.
var shortcuts = map[string]string{
	"s": "status", "ls": "list", "l": "logs", "c": "config", "d": "down", "u": "up",
	"e": "env", "ol": "ollama", "pr": "project", "sw": "swarm",
}

// checkDocker is swapped in tests.
var checkDocker = stack.CheckDocker

// Run executes devstack with args (without the program name) and returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stdout)
		return 0
	}
	switch args[0] {
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	}
	name := args[0]
	if full, ok := shortcuts[name]; ok {
		name = full
	}
	cmd, ok := commands[name]
	if !ok {
		fmt.Fprintf(stderr, "devstack: unknown command %q\n", args[0])
		usage(stderr)
		return 1
	}
	// list and swarm do not need a local Docker daemon.
	if name != "list" && name != "swarm" {
		if err := checkDocker(context.Background()); err != nil {
			fmt.Fprintf(stderr, "devstack: %v\n", err)
			return 1
		}
	}
	if err := cmd(args[1:], stdout); err != nil {
		fmt.Fprintf(stderr, "devstack: %v\n", err)
		return 1
	}
	return 0
}

// expose fills in the proxy hostnames of specs for the project in dir.
func expose(specs []config.Resolved, dir string) error {
	global, err := config.LoadGlobal()
	if err != nil {
		return err
	}
	for i := range specs {
		specs[i].Expose(stack.ProxyLabel(dir), global.Proxy.Port)
	}
	return nil
}

func usage(w io.Writer) {
	names := make([]string, 0, len(commands))
	for n := range commands {
		names = append(names, n)
	}
	sort.Strings(names)
	fmt.Fprintf(w, "Usage: devstack <command>\n\nCommands: %s\n", strings.Join(names, ", "))
}

func list(_ []string, stdout io.Writer) error {
	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tVERSION\tPORTS\tHOSTS\tDESCRIPTION")
	for _, s := range catalog.All() {
		var ports []string
		for _, c := range s.Containers {
			for _, p := range c.Ports {
				ports = append(ports, strconv.Itoa(p.Host))
			}
		}
		var notes []string
		if s.Replica != nil {
			for _, p := range s.Replica.Reader.Ports {
				ports = append(ports, strconv.Itoa(p.Host))
				notes = append(notes, fmt.Sprintf(" (%d only with replica)", p.Host))
			}
		}
		if s.Host != nil {
			for _, p := range s.Host.Ports {
				ports = append(ports, strconv.Itoa(p.Host))
				notes = append(notes, fmt.Sprintf(" (%d only on the host)", p.Host))
			}
		}
		portCol := strings.Join(ports, ",") + strings.Join(notes, "")
		if portCol == "" {
			portCol = "-"
		}
		var hosts []string
		for _, r := range s.Routes() {
			hosts = append(hosts, catalog.HostName(r.Sub, "<project>"))
		}
		hostCol := strings.Join(hosts, ",")
		if hostCol == "" {
			hostCol = "-"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", s.Name, s.Version, portCol, hostCol, s.Description)
	}
	return tw.Flush()
}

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
	cmd, ok := commands[args[0]]
	if !ok {
		fmt.Fprintf(stderr, "devstack: unknown command %q\n", args[0])
		usage(stderr)
		return 1
	}
	if args[0] != "list" {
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
	fmt.Fprintln(tw, "NAME\tVERSION\tPORTS\tDESCRIPTION")
	for _, s := range catalog.All() {
		var ports []string
		for _, p := range s.Ports() {
			ports = append(ports, strconv.Itoa(p.Host))
		}
		portCol := strings.Join(ports, ",")
		if s.Replica != nil {
			for _, p := range s.Replica.Reader.Ports {
				portCol += fmt.Sprintf(" (%d only with replica)", p.Host)
			}
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", s.Name, s.Version, portCol, s.Description)
	}
	return tw.Flush()
}

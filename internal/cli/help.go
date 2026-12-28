package cli

import (
	"fmt"
	"io"
)

// helpSub is one subcommand line inside a command's help section.
type helpSub struct{ usage, desc string }

// helpSection is the help text of one command. helpSections fixes the order
// the help screen lists them in.
type helpSection struct {
	short, name, usage, desc string
	subs                     []helpSub
}

var helpSections = []helpSection{
	{
		short: "u", name: "up", usage: "[--timeout 120s] [service...]",
		desc: "Starts the named services, or the ones in devstack.yaml, or the ones picked in an interactive checklist. Waits until they are healthy and prints connection details.",
	},
	{
		short: "d", name: "down", usage: "[--volumes]",
		desc: "Stops and removes the project's containers. Data is kept unless --volumes is given.",
	},
	{
		short: "s", name: "status", usage: "",
		desc: "Shows each of the project's services with its state and connection details.",
	},
	{
		short: "l", name: "logs", usage: "[service...]",
		desc: "Follows the logs of the named services, or of all the project's services, until Ctrl-C.",
	},
	{
		short: "e", name: "env", usage: "",
		desc: "Prints KEY=VALUE lines for the project's running services, ready for a .env file.",
	},
	{
		short: "ls", name: "list", usage: "",
		desc: "Shows the service catalog: names, default versions, host ports and proxy hostnames. Doesn't need Docker.",
	},
	{
		short: "c", name: "config", usage: "create [--force]",
		desc: "Manages the project's devstack.yaml.",
		subs: []helpSub{{"create [--force]", "Writes devstack.yaml from the project's running containers."}},
	},
	{
		short: "ol", name: "ollama", usage: "ls | pull <model>...",
		desc: "Works with the project's Ollama models.",
		subs: []helpSub{
			{"ls", "Lists the project's Ollama models."},
			{"pull <model>...", "Downloads models."},
		},
	},
	{
		short: "pr", name: "project", usage: "compose",
		desc: "Helps an app container join the stack.",
		subs: []helpSub{{"compose", "Prints a Compose file for an app container that joins the stack's network."}},
	},
	{
		short: "sw", name: "swarm", usage: "create|start|stop|status|delete",
		desc: "Runs a local Docker Swarm in Lima VMs, from any folder. Doesn't need Docker.",
		subs: []helpSub{
			{"create", "Creates the Swarm VMs and forms the cluster."},
			{"start", "Starts the stopped Swarm VMs."},
			{"stop", "Stops the Swarm VMs, keeping their data."},
			{"status", "Shows the Swarm VMs and their state."},
			{"delete", "Deletes the Swarm VMs and their data."},
		},
	},
}

func (s helpSection) print(w io.Writer) {
	heading := s.short + ", " + s.name
	if s.usage != "" {
		heading += " " + s.usage
	}
	fmt.Fprintf(w, "%s\n    %s\n", heading, s.desc)
	for _, sub := range s.subs {
		fmt.Fprintf(w, "      %-18s %s\n", sub.usage, sub.desc)
	}
}

// usage prints the help screen.
func usage(w io.Writer) {
	fmt.Fprint(w, "Usage: devstack <command> [args]\n\n")
	fmt.Fprint(w, "Commands act on the current folder's stack unless noted.\n\n")
	for _, s := range helpSections {
		s.print(w)
		fmt.Fprintln(w)
	}
	fmt.Fprint(w, "Run devstack <command> -h for one command's help.\n")
}

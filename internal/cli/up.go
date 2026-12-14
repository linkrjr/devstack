package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"slices"
	"time"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// startStack and chooseServices are swapped in tests.
var startStack = func(ctx context.Context, dir string, specs []config.Resolved, timeout time.Duration, progress io.Writer) error {
	return stack.ForDir(dir).Up(ctx, specs, timeout, progress)
}

// chooseServices is the seam for `up` with no names and no config file: it
// returns the services to start and, per sub-option key (e.g. "replica"), the
// services that ticked it, no services meaning the user chose nothing.
// running names the services the project already runs.
var chooseServices = func(out io.Writer, running map[string]bool) ([]string, map[string][]string, error) {
	return interactiveChoose(os.Stdin, out, running)
}

const defaultUpTimeout = 120 * time.Second

func up(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("up", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	timeout := fs.Duration("timeout", defaultUpTimeout, "how long to wait for services to become healthy")
	// flag stops at the first service name, so parse again after each one.
	var names []string
	for {
		if err := fs.Parse(args); err != nil {
			return fmt.Errorf("usage: devstack up [--timeout 120s] [service...]: %w", err)
		}
		if fs.NArg() == 0 {
			break
		}
		names = append(names, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if *timeout <= 0 {
		return errors.New("--timeout must be greater than zero")
	}

	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	file, err := config.Load(dir)
	if err != nil {
		return err
	}
	specs, err := config.Resolve(names, file)
	if err != nil {
		return err
	}
	selected := names
	if len(names) == 0 && file != nil {
		for n := range file.Services {
			selected = append(selected, n)
		}
	}
	if len(specs) == 0 {
		if file != nil {
			return errors.New(config.FileName + " lists no services: add some under `services:` or run `devstack up <service>...`")
		}
		cs, err := containers(context.Background(), dir)
		if err != nil {
			return err
		}
		running := map[string]bool{}
		for n, st := range serviceStates(cs) {
			running[n] = st != "stopped"
		}
		names, subs, err := chooseServices(stdout, running)
		if err != nil {
			return err
		}
		selected = names
		if len(names) == 0 {
			fmt.Fprintln(stdout, "No services selected; nothing started.")
			return nil
		}
		if specs, err = config.Resolve(names, file); err != nil {
			return err
		}
		for i := range specs {
			name := specs[i].Service.Name
			specs[i].Replica = slices.Contains(subs["replica"], name)
			specs[i].Host = slices.Contains(subs["host"], name)
			specs[i].Cache = slices.Contains(subs["cache"], name)
			if specs[i].Service.Cloud != "" {
				cloud := catalog.CloudNames()[0]
				for _, c := range catalog.CloudNames() {
					if slices.Contains(subs[cloudKey(c)], name) {
						cloud = c
					}
				}
				specs[i].SetFloci(cloud, nil, slices.Contains(subs["multi_region"], name))
			}
			for _, d := range specs[i].Service.Databases {
				if slices.Contains(subs[databaseKey(d.Name)], name) {
					specs[i].Database = d.Name
				}
			}
		}
		specs = config.AddDatabases(specs, file)
	}
	if err := useRunningDatabases(dir, specs, selected); err != nil {
		return err
	}
	if err := useRunningOllama(dir, file, specs); err != nil {
		return err
	}
	if err := useLGTM(dir, specs); err != nil {
		return err
	}
	if err := expose(specs, dir); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	existed, err := liteLLMExists(ctx, dir)
	if err != nil {
		return err
	}
	if err := startStack(ctx, dir, specs, *timeout, stdout); err != nil {
		if errors.Is(err, context.Canceled) {
			return errors.New("interrupted: containers already created keep running (a later `devstack up` picks them up); `devstack down` stops them")
		}
		return err
	}
	// After the Ollama models are pulled, whether or not this up started litellm or ollama.
	if err := syncLiteLLM(ctx, dir, specs, stdout); err != nil {
		return err
	}
	// A litellm that existed before this up is what it was created as; one this up
	// creates is what the stack and file say.
	var recorded map[string]stack.Settings
	if existed {
		if recorded, err = settingsOf(ctx, dir); err != nil {
			return err
		}
		for i := range specs {
			useRecordedOptions(&specs[i], recorded)
		}
	}
	setRouted(specs, specs, recorded)
	return printConnectionDetails(stdout, specs)
}

// useRunningOllama tells the litellm of specs about the project's Ollama when
// none is among the services being started but one already runs, so that litellm
// routes to it. The running Ollama is the project's container (not stopped), or
// else the host one that devstack.yaml names and that answers. Its models are
// devstack.yaml's, or the default; it is not started or pulled into again.
func useRunningOllama(dir string, file *config.File, specs []config.Resolved) error {
	li := slices.IndexFunc(specs, func(r config.Resolved) bool { return r.Service.Name == "litellm" })
	if li < 0 || slices.ContainsFunc(specs, func(r config.Resolved) bool { return r.Service.Name == "ollama" }) {
		return nil
	}
	ctx := context.Background()
	cs, err := containers(ctx, dir)
	if err != nil {
		return err
	}
	var running *config.Resolved
	if st, ok := serviceStates(cs)["ollama"]; ok && st != "stopped" {
		found, err := config.Resolve([]string{"ollama"}, file)
		if err != nil {
			return err
		}
		running = &found[0]
	} else {
		fromFile, err := config.Resolve(nil, file)
		if err != nil {
			return err
		}
		for _, r := range fromFile {
			if r.Service.Name == "ollama" && r.Host && hostState(r) == "running" {
				running = &r
			}
		}
	}
	if running == nil {
		return nil
	}
	// The same rule as for an Ollama that is being started.
	if err := config.CheckModelList(specs[li], *running); err != nil {
		return err
	}
	specs[li].Ollama = running
	return nil
}

// useLGTM makes each service of specs that sends traces (litellm) send them
// when the service they go to (lgtm) is among specs or already runs.
func useLGTM(dir string, specs []config.Resolved) error {
	var sending []int
	for i, sp := range specs {
		if sp.Service.Traces != nil {
			sending = append(sending, i)
		}
	}
	if len(sending) == 0 {
		return nil
	}
	var running map[string]string
	for _, i := range sending {
		to := specs[i].Service.Traces.Service
		if slices.ContainsFunc(specs, func(o config.Resolved) bool { return o.Service.Name == to }) {
			specs[i].Traces = true
			continue
		}
		if running == nil {
			cs, err := containers(context.Background(), dir)
			if err != nil {
				return err
			}
			running = serviceStates(cs)
		}
		if st, ok := running[to]; ok && st != "stopped" {
			specs[i].Traces = true
		}
	}
	return nil
}

// setRouted gives each litellm of specs the model names it routes given the
// services in stack, which depend on those services. A litellm that has
// recorded settings keeps the names it was created with.
func setRouted(specs, stackSpecs []config.Resolved, recorded map[string]stack.Settings) {
	names := stack.LiteLLMModelNames(stackSpecs)
	for i := range specs {
		if _, created := recorded[specs[i].Service.Name]; specs[i].Service.Name == "litellm" && !created {
			specs[i].Values.Routed = names
		}
	}
}

// liteLLMExists reports whether the project has a litellm container, in any
// state: up starts it as it was created, not as the stack and file say now.
func liteLLMExists(ctx context.Context, dir string) (bool, error) {
	cs, err := containers(ctx, dir)
	if err != nil {
		return false, err
	}
	_, exists := serviceStates(cs)["litellm"]
	return exists, nil
}

// useRunningDatabases makes each database service that is in specs only
// because another service keeps its data in it match the containers it
// already runs, if any: their recorded settings, and replication when its
// reader runs. Up then leaves it as it is. selected names the services the
// user asked for.
func useRunningDatabases(dir string, specs []config.Resolved, selected []string) error {
	var implied []int
	for i, sp := range specs {
		if slices.Contains(selected, sp.Service.Name) {
			continue
		}
		if slices.ContainsFunc(specs, func(o config.Resolved) bool { return o.DatabaseService().Service == sp.Service.Name }) {
			implied = append(implied, i)
		}
	}
	if len(implied) == 0 {
		return nil
	}
	ctx := context.Background()
	cs, err := containers(ctx, dir)
	if err != nil {
		return err
	}
	states := serviceStates(cs)
	var recorded map[string]stack.Settings
	for _, i := range implied {
		sp := &specs[i]
		if st, ok := states[sp.Service.Name]; !ok || st == "stopped" {
			continue
		}
		if recorded == nil {
			if recorded, err = settingsOf(ctx, dir); err != nil {
				return err
			}
		}
		if st, ok := recorded[sp.Service.Name]; ok {
			sp.Version = st.Version
			maps.Copy(sp.Values.Port, st.Ports)
			maps.Copy(sp.Values.Cred, st.Credentials)
		}
		sp.Replica = sp.Service.Replica != nil && hasContainers(cs, []string{sp.Service.Replica.Reader.Name})
	}
	return nil
}

func printConnectionDetails(w io.Writer, specs []config.Resolved) error {
	fmt.Fprintln(w, "\nAll services are healthy.")
	for _, sp := range specs {
		fmt.Fprintf(w, "\n%s\n", sp.Service.Name)
		for _, d := range sp.Connection() {
			v, err := catalog.Render(d.Template, sp.Values)
			if err != nil {
				return fmt.Errorf("%s %s: %w", sp.Service.Name, d.Label, err)
			}
			fmt.Fprintf(w, "  %s: %s\n", d.Label, v)
		}
	}
	return nil
}

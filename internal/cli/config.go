package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// settingsOf is swapped in tests.
var settingsOf = realSettings

func realSettings(ctx context.Context, dir string) (map[string]stack.Settings, error) {
	return stack.ForDir(dir).Settings(ctx)
}

const configUsage = "usage: devstack config create [--force]"

func configCommand(args []string, stdout io.Writer) error {
	if len(args) == 0 || args[0] != "create" {
		return errors.New(configUsage)
	}
	return configCreate(args[1:], stdout)
}

// configCreate writes ./devstack.yaml from the project's containers.
func configCreate(args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("config create", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	force := fs.Bool("force", false, "")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return errors.New(configUsage)
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	path := filepath.Join(dir, config.FileName)
	if _, err := os.Stat(path); err == nil && !*force {
		return fmt.Errorf("%s already exists: use --force to overwrite it", path)
	}

	ctx := context.Background()
	cs, err := containers(ctx, dir)
	if err != nil {
		return err
	}
	states := serviceStates(cs)
	var names []string
	for n, st := range states {
		if st != "stopped" {
			names = append(names, n)
		}
	}
	// A file --force is about to replace may be unreadable; it is only the
	// fallback for containers that recorded no settings.
	file, _ := config.Load(dir)
	// An Ollama on the host has no container, so only the file says it is
	// part of the project; a container, if there is one, wins.
	onHost := map[string]bool{}
	if fromFile, err := config.Resolve(nil, file); err == nil {
		for _, r := range fromFile {
			if _, ok := states[r.Service.Name]; r.Host && !ok && hostState(r) == "running" {
				onHost[r.Service.Name] = true
				names = append(names, r.Service.Name)
			}
		}
	}
	if len(names) == 0 {
		return errors.New("no service has a container in this project: start some with `devstack up`")
	}
	specs, err := config.Resolve(names, file)
	if err != nil && file != nil {
		// --force replaces a file that fails validation too.
		specs, err = config.Resolve(names, nil)
	}
	if err != nil {
		return err
	}
	recorded, err := settingsOf(ctx, dir)
	if err != nil {
		return err
	}
	var included, notes []string
	for i := range specs {
		sp := &specs[i]
		if st, ok := recorded[sp.Service.Name]; ok {
			useRecordedFloci(sp, recorded)
			sp.Version = st.Version
			maps.Copy(sp.Values.Port, st.Ports)
			maps.Copy(sp.Values.Cred, st.Credentials)
			if _, ok := sp.Service.Database(st.Database); ok {
				sp.Database = st.Database
			}
			useRecordedOptions(sp, recorded)
			if st.PasswordSet && !slices.ContainsFunc(sp.Service.Credentials, func(c catalog.Credential) bool {
				return c.Name == "password" && sp.Values.Cred["password"] != c.Value
			}) {
				who := map[string]string{"n8n": "owner", "activepieces": "admin"}[sp.Service.Name]
				notes = append(notes, fmt.Sprintf("%s: its %s password is not recorded: add it under services.%[1]s.credentials.password in devstack.yaml, or down and up will reset it to the default", sp.Service.Name, who))
			}
		}
		sp.Host = onHost[sp.Service.Name]
		sp.Replica = sp.Service.Replica != nil && hasContainers(cs, []string{sp.Service.Replica.Reader.Name})
		// A container that is still starting cannot be asked yet: its
		// models stay as devstack.yaml (or the default) has them.
		if len(sp.Service.Models) > 0 && (sp.Host || states[sp.Service.Name] == "running") {
			models, err := listModels(ctx, dir, *sp)
			if err != nil {
				return err
			}
			sp.Values.Models = nil
			for _, m := range models {
				sp.Values.Models = append(sp.Values.Models, m.Name)
			}
		}
		included = append(included, sp.Service.Name)
	}
	body, err := config.Marshal(specs)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, body, 0o644); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Wrote %s with: %s\n", path, strings.Join(included, ", "))
	for _, n := range notes {
		fmt.Fprintln(stdout, n)
	}
	return nil
}

package cli

import (
	"context"
	"errors"
	"io"
	"strings"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// ensureActivepiecesAdmin is swapped in tests.
var ensureActivepiecesAdmin = realEnsureActivepiecesAdmin

func realEnsureActivepiecesAdmin(ctx context.Context, dir string, ap config.Resolved, progress io.Writer) (bool, error) {
	return stack.ForDir(dir).EnsureActivepiecesAdmin(ctx, ap, progress)
}

// addActivepiecesConnections is swapped in tests.
var addActivepiecesConnections = realAddActivepiecesConnections

func realAddActivepiecesConnections(ctx context.Context, dir string, ap config.Resolved, conns []stack.ActivepiecesConnection, progress io.Writer) error {
	return stack.ForDir(dir).AddActivepiecesConnections(ctx, ap, conns, progress)
}

// importActivepiecesFlows is swapped in tests.
var importActivepiecesFlows = realImportActivepiecesFlows

func realImportActivepiecesFlows(ctx context.Context, dir string, ap config.Resolved, progress io.Writer) error {
	return stack.ForDir(dir).ImportActivepiecesFlows(ctx, ap, progress)
}

// syncActivepieces brings the Activepieces that runs in the project up to date
// with the project: it creates the admin when Activepieces has no user yet, then
// adds the connections it lacks to the services that run and imports the flow
// files it lacks. It does nothing, and prints nothing, when no Activepieces runs. The Activepieces
// is read from what runs: its recorded settings hold the admin email it was
// created with; the password is devstack.yaml's, since the container is never
// given it. When the admin login no longer signs in, the later steps are
// skipped.
func syncActivepieces(ctx context.Context, dir string, file *config.File, progress io.Writer) error {
	cs, err := containers(ctx, dir)
	if err != nil {
		return err
	}
	if serviceStates(cs)["activepieces"] != "running" {
		return nil
	}
	recorded, err := settingsOf(ctx, dir)
	if err != nil {
		return err
	}
	ap, err := runningLoginService("activepieces", dir, file, recorded)
	if err != nil {
		return err
	}
	signedIn, err := ensureActivepiecesAdmin(ctx, dir, ap, progress)
	if err != nil || !signedIn {
		return err
	}
	if conns := stack.ActivepiecesConnections(cs, recorded); len(conns) > 0 {
		if err := addActivepiecesConnections(ctx, dir, ap, conns, progress); err != nil {
			return err
		}
	}
	if ap.Workflows == "" {
		return nil
	}
	if err := importActivepiecesFlows(ctx, dir, ap, progress); err != nil {
		// One line per flow file that failed; each gets the prefix.
		return errors.New(strings.ReplaceAll(err.Error(), "\n", "\ndevstack: "))
	}
	return nil
}

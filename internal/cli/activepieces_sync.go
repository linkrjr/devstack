package cli

import (
	"context"
	"io"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// ensureActivepiecesAdmin is swapped in tests.
var ensureActivepiecesAdmin = realEnsureActivepiecesAdmin

func realEnsureActivepiecesAdmin(ctx context.Context, dir string, ap config.Resolved, progress io.Writer) (bool, error) {
	return stack.ForDir(dir).EnsureActivepiecesAdmin(ctx, ap, progress)
}

// syncActivepieces brings the Activepieces that runs in the project up to date
// with the project: it creates the admin when Activepieces has no user yet. It
// does nothing, and prints nothing, when no Activepieces runs. The Activepieces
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
	return nil
}

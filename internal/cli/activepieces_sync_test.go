package cli

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/config"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// apSync records what the Activepieces admin step was asked to do.
type apSync struct {
	calls int
	ap    config.Resolved
}

// withActivepiecesAdmin swaps the admin step: it prints lines, then answers
// signedIn and err.
func withActivepiecesAdmin(t *testing.T, signedIn bool, err error, lines ...string) *apSync {
	t.Helper()
	s := &apSync{}
	ensureActivepiecesAdmin = func(_ context.Context, _ string, ap config.Resolved, progress io.Writer) (bool, error) {
		s.calls++
		s.ap = ap
		for _, l := range lines {
			io.WriteString(progress, l+"\n")
		}
		return signedIn, err
	}
	t.Cleanup(func() { ensureActivepiecesAdmin = realEnsureActivepiecesAdmin })
	return s
}

func TestUpCreatesTheActivepiecesAdminWithTheLoginTheContainerWasCreatedWith(t *testing.T) { // AC7, AC8
	inProject(t, "services:\n  activepieces:\n    credentials:\n      password: \"Secret-pass1!\"\n")
	withContainers(healthy("activepieces"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{"activepieces": {Version: "0.95.0", Credentials: map[string]string{"email": "me@example.com"}}})
	s := withActivepiecesAdmin(t, true, nil)
	code, _, errOut := run("up", "redis")
	if code != 0 || s.calls != 1 {
		t.Fatalf("code=%d stderr=%q calls=%d", code, errOut, s.calls)
	}
	// The email is the recorded one, the password devstack.yaml's, the URL the proxy's.
	if s.ap.Values.Cred["email"] != "me@example.com" || s.ap.Values.Cred["password"] != "Secret-pass1!" || !strings.HasPrefix(s.ap.Values.URL["ui"], "http://activepieces.") {
		t.Errorf("activepieces = %+v", s.ap.Values)
	}
}

func TestUpRunsTheActivepiecesAdminStepEvenWhenThatUpDidNotStartActivepieces(t *testing.T) {
	call := inProject(t, "")
	withContainers(healthy("activepieces"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{})
	s := withActivepiecesAdmin(t, true, nil)
	run("up", "redis")
	if len(call.names) != 1 || call.names[0] != "redis" || s.calls != 1 {
		t.Errorf("started %v, admin step ran %d times", call.names, s.calls)
	}
}

func TestUpSkipsTheActivepiecesAdminStepWhenActivepiecesIsNotRunning(t *testing.T) {
	for name, cs := range map[string][]stack.Container{
		"none":    {healthy("postgres")},
		"stopped": {{Service: "activepieces", State: "exited"}, healthy("postgres")},
	} {
		inProject(t, "")
		withContainers(cs...)
		withRecorded(t, map[string]stack.Settings{})
		s := withActivepiecesAdmin(t, true, nil)
		run("up", "redis")
		if s.calls != 0 {
			t.Errorf("%s: admin step ran", name)
		}
	}
}

func TestUpPrintsTheChangedLoginWarningAndExitsZero(t *testing.T) { // AC9
	inProject(t, "")
	withContainers(healthy("activepieces"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{})
	withActivepiecesAdmin(t, false, nil, "activepieces: the admin login in devstack.yaml applies only to a new data volume; run devstack down --volumes to reset")
	code, out, _ := run("up", "redis")
	if code != 0 || !strings.Contains(out, "activepieces: the admin login in devstack.yaml applies only to a new data volume; run devstack down --volumes to reset\n") {
		t.Errorf("code=%d output=%q", code, out)
	}
}

func TestUpExitsWithAnErrorWhenTheActivepiecesAdminCannotBeCreated(t *testing.T) {
	inProject(t, "")
	withContainers(healthy("activepieces"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{})
	withActivepiecesAdmin(t, false, errors.New("activepieces: cannot create the admin: boom"))
	code, _, errOut := run("up", "redis")
	if code != 1 || !strings.Contains(errOut, "devstack: activepieces: cannot create the admin: boom") {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

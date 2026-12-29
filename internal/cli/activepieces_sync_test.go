package cli

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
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

// apConnections records what the Activepieces connections step was asked to add.
type apConnections struct {
	calls int
	ap    config.Resolved
	conns []stack.ActivepiecesConnection
}

func (s *apConnections) names() string {
	var out []string
	for _, c := range s.conns {
		out = append(out, c.Name)
	}
	return strings.Join(out, ",")
}

func withActivepiecesConnections(t *testing.T, err error, lines ...string) *apConnections {
	t.Helper()
	s := &apConnections{}
	addActivepiecesConnections = func(_ context.Context, _ string, ap config.Resolved, conns []stack.ActivepiecesConnection, progress io.Writer) error {
		s.calls++
		s.ap, s.conns = ap, conns
		for _, l := range lines {
			io.WriteString(progress, l+"\n")
		}
		return err
	}
	t.Cleanup(func() { addActivepiecesConnections = realAddActivepiecesConnections })
	return s
}

func TestUpAddsActivepiecesConnectionsForTheRunningServicesWhenActivepiecesRuns(t *testing.T) { // AC21, AC24
	inProject(t, "")
	withContainers(healthy("activepieces"), healthy("postgres"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{"activepieces": {Version: "0.95.0", Credentials: map[string]string{"email": "me@example.com"}}})
	withActivepiecesAdmin(t, true, nil)
	s := withActivepiecesConnections(t, nil, `activepieces: added connection "postgres"`)
	code, out, errOut := run("up", "postgres", "redis")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	// Redis gets no connection.
	if s.calls != 1 || s.names() != "postgres" {
		t.Errorf("calls=%d connections=%q", s.calls, s.names())
	}
	if !strings.Contains(out, "activepieces: added connection \"postgres\"\n") {
		t.Errorf("output = %q", out)
	}
	if s.ap.Values.Cred["email"] != "me@example.com" || !strings.HasPrefix(s.ap.Values.URL["ui"], "http://activepieces.") {
		t.Errorf("activepieces = %+v", s.ap.Values)
	}
}

func TestUpAddsActivepiecesConnectionsEvenWhenThatUpDidNotStartActivepieces(t *testing.T) { // AC24
	call := inProject(t, "")
	withContainers(healthy("activepieces"), healthy("postgres"))
	withRecorded(t, map[string]stack.Settings{})
	withActivepiecesAdmin(t, true, nil)
	s := withActivepiecesConnections(t, nil)
	run("up", "postgres")
	if len(call.names) != 1 || call.names[0] != "postgres" || s.calls != 1 {
		t.Errorf("started %v, connections step ran %d times", call.names, s.calls)
	}
}

func TestUpSkipsActivepiecesConnectionsWhenTheAdminLoginNoLongerSignsIn(t *testing.T) { // AC9
	inProject(t, "")
	withContainers(healthy("activepieces"), healthy("postgres"))
	withRecorded(t, map[string]stack.Settings{})
	withActivepiecesAdmin(t, false, nil)
	s := withActivepiecesConnections(t, nil)
	if code, _, _ := run("up", "postgres"); code != 0 || s.calls != 0 {
		t.Errorf("code=%d, connections step ran %d times", code, s.calls)
	}
}

func TestUpExitsWithAnErrorWhenAnActivepiecesConnectionCannotBeAdded(t *testing.T) { // AC25
	inProject(t, "")
	withContainers(healthy("activepieces"), healthy("postgres"))
	withRecorded(t, map[string]stack.Settings{})
	withActivepiecesAdmin(t, true, nil)
	withActivepiecesConnections(t, errors.New(`activepieces: cannot add connection "postgres": boom`))
	code, _, errOut := run("up", "postgres")
	if code != 1 || !strings.Contains(errOut, `devstack: activepieces: cannot add connection "postgres": boom`) {
		t.Errorf("code=%d stderr=%q", code, errOut)
	}
}

func TestUpAddsNoActivepiecesConnectionsWhenActivepiecesIsNotRunning(t *testing.T) {
	inProject(t, "")
	withContainers(healthy("postgres"))
	withRecorded(t, map[string]stack.Settings{})
	withActivepiecesAdmin(t, true, nil)
	s := withActivepiecesConnections(t, nil)
	run("up", "postgres")
	if s.calls != 0 {
		t.Error("connections step ran")
	}
}

// apImport records what the flow import step was asked to do.
type apImport struct {
	calls int
	ap    config.Resolved
}

func withActivepiecesImport(t *testing.T, err error, lines ...string) *apImport {
	t.Helper()
	s := &apImport{}
	importActivepiecesFlows = func(_ context.Context, _ string, ap config.Resolved, progress io.Writer) error {
		s.calls++
		s.ap = ap
		for _, l := range lines {
			io.WriteString(progress, l+"\n")
		}
		return err
	}
	t.Cleanup(func() { importActivepiecesFlows = realImportActivepiecesFlows })
	return s
}

func projectWithFlows(t *testing.T) {
	t.Helper()
	inProject(t, "services:\n  activepieces:\n    flows: ./flows\n")
	if err := os.Mkdir("flows", 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestUpImportsTheFlowsOfTheFolderInDevstackYAMLAfterTheConnections(t *testing.T) { // AC26
	projectWithFlows(t)
	withContainers(healthy("activepieces"), healthy("postgres"))
	withRecorded(t, map[string]stack.Settings{})
	withActivepiecesAdmin(t, true, nil)
	conns := withActivepiecesConnections(t, nil, `activepieces: added connection "postgres"`)
	flows := withActivepiecesImport(t, nil, `activepieces: imported flow "Daily report"`)
	code, out, errOut := run("up", "postgres")
	if code != 0 || conns.calls != 1 || flows.calls != 1 {
		t.Fatalf("code=%d stderr=%q connections %d, flows %d", code, errOut, conns.calls, flows.calls)
	}
	if !strings.HasSuffix(flows.ap.Workflows, "flows") || !filepath.IsAbs(flows.ap.Workflows) {
		t.Errorf("flows folder = %q", flows.ap.Workflows)
	}
	conn, flow := strings.Index(out, `added connection "postgres"`), strings.Index(out, `imported flow "Daily report"`)
	if conn < 0 || flow < conn {
		t.Errorf("output = %q", out)
	}
}

func TestUpImportsFlowsEvenWithNoConnectionsToAddAndWhenActivepiecesWasNotStartedByIt(t *testing.T) { // AC26
	projectWithFlows(t)
	withContainers(healthy("activepieces"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{})
	withActivepiecesAdmin(t, true, nil)
	conns := withActivepiecesConnections(t, nil)
	flows := withActivepiecesImport(t, nil)
	if code, _, errOut := run("up", "redis"); code != 0 || conns.calls != 0 || flows.calls != 1 {
		t.Errorf("code=%d stderr=%q connections %d, flows %d", code, errOut, conns.calls, flows.calls)
	}
}

func TestUpImportsNoFlowsWithoutTheFlowsKeyOrWhenActivepiecesIsNotRunningOrTheLoginIsRefused(t *testing.T) { // AC9, AC26
	inProject(t, "")
	withContainers(healthy("activepieces"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{})
	withActivepiecesAdmin(t, true, nil)
	flows := withActivepiecesImport(t, nil)
	run("up", "redis")
	if flows.calls != 0 {
		t.Error("imported without the flows key")
	}
	projectWithFlows(t)
	withContainers(healthy("redis"))
	run("up", "redis")
	if flows.calls != 0 {
		t.Error("imported while Activepieces is not running")
	}
	withContainers(healthy("activepieces"), healthy("redis"))
	withActivepiecesAdmin(t, false, nil)
	run("up", "redis")
	if flows.calls != 0 {
		t.Error("imported although the admin login is refused")
	}
}

func TestUpExitsWithAnErrorPerFlowFileThatCannotBeImported(t *testing.T) { // AC29
	projectWithFlows(t)
	withContainers(healthy("activepieces"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{})
	withActivepiecesAdmin(t, true, nil)
	withActivepiecesImport(t, errors.New("activepieces: cannot import flow file a.json: bad\nactivepieces: cannot import flow file b.json: worse"), `activepieces: imported flow "Good"`)
	code, out, errOut := run("up", "redis")
	want := "devstack: activepieces: cannot import flow file a.json: bad\ndevstack: activepieces: cannot import flow file b.json: worse\n"
	if code != 1 || !strings.Contains(errOut, want) || !strings.Contains(out, `imported flow "Good"`) {
		t.Errorf("code=%d stderr=%q stdout=%q", code, errOut, out)
	}
}

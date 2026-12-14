package cli

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// checklistOf is the catalog reduced to the named services, in catalog order.
func checklistOf(names ...string) []catalog.Service {
	var svcs []catalog.Service
	for _, s := range catalog.All() {
		for _, n := range names {
			if s.Name == n {
				svcs = append(svcs, s)
			}
		}
	}
	return svcs
}

func TestCheckingLiteLLMShowsNoDatabaseTickedAndThePostgresChoiceRightUnderIt(t *testing.T) {
	var out strings.Builder
	_, subs, _ := runChecklist(&keyReader{keys: []string{arrowDown, " ", "\r"}}, &out, checklistOf("postgres", "litellm"), 80, nil)
	frame := lastFrame(out.String())
	if !strings.Contains(frame, "[x] litellm") || !strings.Contains(frame, "(x) no database") || !strings.Contains(frame, "( ) use the PostgreSQL database") {
		t.Errorf("frame = %q", frame)
	}
	if strings.Index(frame, "(x) no database") < strings.Index(frame, "litellm") {
		t.Errorf("the database rows are not under litellm: %q", frame)
	}
	if !reflect.DeepEqual(subs, map[string][]string{"database:none": {"litellm"}}) {
		t.Errorf("subs = %v, want only the no database choice", subs)
	}
}

func TestPickingPostgresUnderLiteLLMChecksPostgresUnlessItIsRunning(t *testing.T) {
	keys := []string{arrowDown, " ", arrowDown, arrowDown, " ", "\r"}
	names, subs, _ := runChecklist(&keyReader{keys: keys}, io.Discard, checklistOf("postgres", "litellm"), 80, nil)
	if !reflect.DeepEqual(names, []string{"postgres", "litellm"}) || !reflect.DeepEqual(subs, map[string][]string{"database:postgres": {"litellm"}}) {
		t.Errorf("names = %v, subs = %v", names, subs)
	}
	names, _, _ = runChecklist(&keyReader{keys: keys}, io.Discard, checklistOf("postgres", "litellm"), 80, map[string]bool{"postgres": true})
	if !reflect.DeepEqual(names, []string{"litellm"}) {
		t.Errorf("names = %v, want litellm only: postgres is running", names)
	}
}

func TestUncheckingLiteLLMHidesItsDatabaseRowsAndClearsTheirTicks(t *testing.T) {
	var out strings.Builder
	keys := []string{" ", arrowDown, arrowDown, " ", arrowUp, arrowUp, " ", "\r"}
	names, subs, _ := runChecklist(&keyReader{keys: keys}, &out, checklistOf("litellm"), 80, nil)
	if strings.Contains(lastFrame(out.String()), "database") || len(names) != 0 || len(subs) != 0 {
		t.Errorf("frame = %q, names = %v, subs = %v", lastFrame(out.String()), names, subs)
	}
}

func TestLiteLLMHasNoOllamaRowInTheChecklist(t *testing.T) {
	var rows []string
	for _, o := range subOptions(checklistOf("litellm")[0]) {
		rows = append(rows, o.label)
	}
	if !reflect.DeepEqual(rows, []string{"no database", "use the PostgreSQL database", "cache responses in Redis"}) {
		t.Errorf("rows = %v", rows)
	}
}

func TestUpFromTheChecklistWithPostgresChosenStartsLiteLLMOnPostgres(t *testing.T) {
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"litellm"}, map[string][]string{"database:postgres": {"litellm"}}, nil
	}
	code, out, errOut := run("up")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if strings.Join(call.names, ",") != "postgres,litellm" || call.specs[1].Database != "postgres" {
		t.Errorf("started %v, litellm database %q", call.names, call.specs[1].Database)
	}
	if want := "Admin UI: http://litellm." + label(t) + ".localhost/ui (admin / admin)\n"; !strings.Contains(out, want) {
		t.Errorf("up output lacks %q:\n%s", want, out)
	}
}

func TestUpFromTheChecklistWithNoDatabaseStartsLiteLLMAloneWithoutAnAdminUI(t *testing.T) {
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"litellm"}, map[string][]string{"database:none": {"litellm"}}, nil
	}
	_, out, _ := run("up")
	if strings.Join(call.names, ",") != "litellm" || strings.Contains(out, "Admin UI") {
		t.Errorf("started %v; output:\n%s", call.names, out)
	}
}

func TestUpPrintsTheAdminUIWithItsLoginWhenTheFileAsksForPostgres(t *testing.T) {
	inProject(t, "services:\n  litellm:\n    database: postgres\n    credentials:\n      user: me\n      password: pw\n")
	_, out, _ := run("up")
	if want := "Admin UI: http://litellm." + label(t) + ".localhost/ui (me / pw)\n"; !strings.Contains(out, want) {
		t.Errorf("up output lacks %q:\n%s", want, out)
	}
}

func TestStatusShowsTheAdminUIOfALiteLLMStartedOnPostgres(t *testing.T) {
	inProjectWithContainers(t, healthy("litellm"), healthy("postgres"))
	withRecorded(t, map[string]stack.Settings{"litellm": {Version: "v1.113.4", Database: "postgres"}})
	_, out, _ := run("status")
	if !strings.Contains(out, "Admin UI: http://litellm."+label(t)+".localhost/ui (admin / admin)") {
		t.Errorf("status = %q", out)
	}
}

func TestStatusShowsNoAdminUIForALiteLLMWithoutADatabase(t *testing.T) {
	inProjectWithContainers(t, healthy("litellm"))
	withRecorded(t, map[string]stack.Settings{"litellm": {Version: "v1.113.4"}})
	if _, out, _ := run("status"); strings.Contains(out, "Admin UI") {
		t.Errorf("status = %q", out)
	}
}

func TestConfigCreateWritesDatabasePostgresForALiteLLMRunningOnIt(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("litellm"), healthy("postgres"))
	withRecorded(t, map[string]stack.Settings{"litellm": {Version: "v1.113.4", Database: "postgres"}})
	if code, _, errOut := run("config", "create"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	if got, want := readConfig(t, dir), "services:\n  postgres:\n  litellm:\n    database: postgres\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateWritesNoDatabaseKeyForALiteLLMWithoutOne(t *testing.T) {
	dir := inProjectWithContainers(t, healthy("litellm"))
	withRecorded(t, map[string]stack.Settings{"litellm": {Version: "v1.113.4"}})
	if code, _, _ := run("config", "create"); code != 0 {
		t.Fatal(code)
	}
	if got, want := readConfig(t, dir), "services:\n  litellm:\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

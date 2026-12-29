package cli

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/catalog"
	"github.com/linkrjr/infrastructure/internal/stack"
)

// aiAgentSvcs are postgres and redis followed by the AI Agents group: n8n, activepieces.
func aiAgentSvcs(t *testing.T) []catalog.Service {
	t.Helper()
	var out []catalog.Service
	for _, s := range catalog.All() {
		if s.Name == "postgres" || s.Name == "redis" || s.Name == "n8n" || s.Name == "activepieces" {
			out = append(out, s)
		}
	}
	return out
}

// openActivepieces moves to activepieces under the opened group and checks it.
var openActivepieces = []string{arrowDown, arrowDown, arrowRight, arrowDown, arrowDown, " "}

func TestTheAIAgentsGroupHoldsN8NThenActivepieces(t *testing.T) { // AC34
	var out strings.Builder
	names, _, _ := runChecklist(&keyReader{keys: []string{arrowDown, arrowDown, arrowRight, "\r"}}, &out, aiAgentSvcs(t), 100, nil)
	rows := rowsOf(out.String())
	var order []string
	for _, r := range rows {
		for _, n := range []string{"n8n", "activepieces"} {
			if strings.HasPrefix(r, "    [ ] "+n+" ") || strings.HasPrefix(r, ">   [ ] "+n+" ") {
				order = append(order, n)
			}
		}
	}
	if !reflect.DeepEqual(order, []string{"n8n", "activepieces"}) || len(names) != 0 {
		t.Errorf("order=%v names=%v rows=%q", order, names, rows)
	}
	// Collapsed, neither is shown, and the count covers activepieces too.
	out.Reset()
	names, _, _ = runChecklist(&keyReader{keys: append(append([]string{}, openActivepieces...), arrowUp, arrowUp, arrowLeft, "\r")}, &out, aiAgentSvcs(t), 100, nil)
	rows = rowsOf(out.String())
	if !contains(rows, "▸ AI Agents (1 selected)") || contains(rows, "activepieces") || !reflect.DeepEqual(names, []string{"activepieces"}) {
		t.Errorf("names=%v rows=%q", names, rows)
	}
}

func TestCheckingActivepiecesShowsItsDatabaseChoiceAndQueueModeRightUnderIt(t *testing.T) { // AC35
	var out strings.Builder
	names, subs, _ := runChecklist(&keyReader{keys: append(append([]string{}, openActivepieces...), "\r")}, &out, aiAgentSvcs(t), 120, nil)
	rows := rowsOf(out.String())
	at := -1
	for i, r := range rows {
		if strings.Contains(r, "[x] activepieces") {
			at = i
		}
	}
	want := []string{"(x) use the embedded PGlite database", "( ) use the PostgreSQL database", "[ ] queue mode with Redis workers"}
	if at < 0 || len(rows) < at+4 {
		t.Fatalf("rows = %q", rows)
	}
	for i, w := range want {
		if got := rows[at+1+i]; !strings.HasSuffix(got, w) || len(got)-len(strings.TrimLeft(got, " >")) != 8 {
			t.Errorf("row under activepieces %d = %q, want %q indented by 8", i, got, w)
		}
	}
	if !reflect.DeepEqual(names, []string{"activepieces"}) || !reflect.DeepEqual(subs, map[string][]string{"database:pglite": {"activepieces"}}) {
		t.Errorf("names=%v subs=%v", names, subs)
	}
}

func TestPickingPostgreSQLForActivepiecesChecksPostgres(t *testing.T) { // AC35
	keys := append(append([]string{}, openActivepieces...), arrowDown, arrowDown, " ", "\r")
	names, subs, _ := runChecklist(&keyReader{keys: keys}, io.Discard, aiAgentSvcs(t), 120, nil)
	if !reflect.DeepEqual(names, []string{"postgres", "activepieces"}) || !reflect.DeepEqual(subs, map[string][]string{"database:postgres": {"activepieces"}}) {
		t.Errorf("names=%v subs=%v", names, subs)
	}
}

func TestTickingActivepiecesQueueModePicksPostgreSQLAndChecksPostgresAndRedis(t *testing.T) { // AC35
	keys := append(append([]string{}, openActivepieces...), arrowDown, arrowDown, arrowDown, " ", "\r")
	names, subs, _ := runChecklist(&keyReader{keys: keys}, io.Discard, aiAgentSvcs(t), 120, nil)
	if !reflect.DeepEqual(names, []string{"postgres", "redis", "activepieces"}) || !reflect.DeepEqual(subs, map[string][]string{"database:postgres": {"activepieces"}, "queue": {"activepieces"}}) {
		t.Errorf("names=%v subs=%v", names, subs)
	}
	// Running postgres and redis are not checked.
	names, subs, _ = runChecklist(&keyReader{keys: keys}, io.Discard, aiAgentSvcs(t), 120, map[string]bool{"postgres": true, "redis": true})
	if !reflect.DeepEqual(names, []string{"activepieces"}) || !reflect.DeepEqual(subs["queue"], []string{"activepieces"}) || !reflect.DeepEqual(subs["database:postgres"], []string{"activepieces"}) {
		t.Errorf("running: names=%v subs=%v", names, subs)
	}
	// Picking PGlite again unticks queue mode.
	keys = append(append([]string{}, keys[:len(keys)-1]...), arrowUp, arrowUp, " ", "\r")
	_, subs, _ = runChecklist(&keyReader{keys: keys}, io.Discard, aiAgentSvcs(t), 120, nil)
	if _, queued := subs["queue"]; queued || !reflect.DeepEqual(subs["database:pglite"], []string{"activepieces"}) {
		t.Errorf("after PGlite: subs=%v", subs)
	}
}

func TestUncheckingActivepiecesHidesItsRowsAndClearsTheirTicks(t *testing.T) { // AC35
	keys := append(append([]string{}, openActivepieces...), arrowDown, arrowDown, arrowDown, " ", arrowUp, arrowUp, arrowUp, " ")
	var out strings.Builder
	names, subs, _ := runChecklist(&keyReader{keys: append(keys, "\r")}, &out, aiAgentSvcs(t), 120, nil)
	rows := rowsOf(out.String())
	if contains(rows, "PGlite") || contains(rows, "queue mode") || !contains(rows, "[ ] activepieces") {
		t.Errorf("rows = %q", rows)
	}
	if !reflect.DeepEqual(names, []string{"postgres", "redis"}) || len(subs) != 0 {
		t.Errorf("names=%v subs=%v", names, subs)
	}
}

func TestActivepiecesHasNoRowsForWorkersOrFlows(t *testing.T) { // AC35
	var labels []string
	for _, s := range aiAgentSvcs(t) {
		if s.Name != "activepieces" {
			continue
		}
		for _, o := range subOptions(s) {
			labels = append(labels, o.label)
		}
	}
	if want := []string{"use the embedded PGlite database", "use the PostgreSQL database", "queue mode with Redis workers"}; !reflect.DeepEqual(labels, want) {
		t.Errorf("labels = %q, want %q", labels, want)
	}
}

func TestUpFromTheChecklistWithQueueModeTickedStartsActivepiecesInQueueModeWithOneWorker(t *testing.T) { // AC35
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"postgres", "redis", "activepieces"}, map[string][]string{"database:postgres": {"activepieces"}, "queue": {"activepieces"}}, nil
	}
	code, out, errOut := run("up")
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	ap := activepiecesOf(t, call)
	if !ap.Queue || ap.Workers != 1 || ap.Database != "postgres" || strings.Join(call.names, ",") != "postgres,redis,activepieces" {
		t.Errorf("started %v: queue=%v workers=%d database=%q", call.names, ap.Queue, ap.Workers, ap.Database)
	}
	if !strings.Contains(out, "queue mode, 1 worker(s)") {
		t.Errorf("output:\n%s", out)
	}
}

func TestUpFromTheChecklistWithoutTheDatabaseTickedStartsActivepiecesOnPGlite(t *testing.T) { // AC35
	call := inProject(t, "")
	chooseServices = func(io.Writer, map[string]bool) ([]string, map[string][]string, error) {
		return []string{"activepieces"}, map[string][]string{"database:pglite": {"activepieces"}}, nil
	}
	_, out, _ := run("up")
	ap := activepiecesOf(t, call)
	if ap.Queue || ap.Database != "pglite" || strings.Contains(out, "queue mode") {
		t.Errorf("queue=%v database=%q output:\n%s", ap.Queue, ap.Database, out)
	}
}

func TestConfigCreateWritesActivepiecesDatabaseQueueAndWorkersAndCredentialsOnlyWhereTheyDiffer(t *testing.T) { // AC36
	dir := inProjectWithContainers(t, healthy("activepieces"), healthy("activepieces-worker-1"), healthy("activepieces-worker-2"), healthy("postgres"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{
		"activepieces": {Version: "0.95.0", Database: "postgres", Queue: true, Workers: 2, Credentials: map[string]string{"email": "me@example.com"}},
	})
	if code, _, errOut := run("config", "create"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	want := "services:\n  postgres:\n  redis:\n  activepieces:\n    credentials:\n      email: me@example.com\n    database: postgres\n    queue: true\n    workers: 2\n"
	if got := readConfig(t, dir); got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateWritesNoWorkersForTheDefaultOfOneAndNothingForAPlainActivepieces(t *testing.T) { // AC36
	dir := inProjectWithContainers(t, healthy("activepieces"), healthy("postgres"), healthy("redis"))
	withRecorded(t, map[string]stack.Settings{"activepieces": {Version: "0.95.0", Database: "postgres", Queue: true, Workers: 1}})
	run("config", "create")
	if got, want := readConfig(t, dir), "services:\n  postgres:\n  redis:\n  activepieces:\n    database: postgres\n    queue: true\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
	dir = inProjectWithContainers(t, healthy("activepieces"))
	withRecorded(t, map[string]stack.Settings{"activepieces": {Version: "0.95.0", Database: "pglite"}})
	run("config", "create")
	if got, want := readConfig(t, dir), "services:\n  activepieces:\n"; got != want {
		t.Errorf("plain: file = %q, want %q", got, want)
	}
}

func TestConfigCreateWritesTheFlowsFolderActivepiecesWasStartedWith(t *testing.T) { // AC36
	dir := inProjectWithContainers(t, healthy("activepieces"))
	withRecorded(t, map[string]stack.Settings{"activepieces": {Version: "0.95.0", Workflows: "./flows"}})
	run("config", "create")
	if got, want := readConfig(t, dir), "services:\n  activepieces:\n    flows: ./flows\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateWritesTheVersionWhenItDiffers(t *testing.T) { // AC36
	dir := inProjectWithContainers(t, healthy("activepieces"))
	withRecorded(t, map[string]stack.Settings{"activepieces": {Version: "0.94.0"}})
	run("config", "create")
	if got, want := readConfig(t, dir), "services:\n  activepieces:\n    version: 0.94.0\n"; got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

func TestConfigCreateKeepsActivepiecesFlowsFolderAndPasswordFromTheExistingFile(t *testing.T) { // AC36
	dir := inProjectWithContainers(t, healthy("activepieces"))
	if err := os.Mkdir(filepath.Join(dir, "aflows"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeConfig(t, dir, "services:\n  activepieces:\n    flows: ./aflows\n    credentials:\n      password: Secret-pass1!\n")
	withRecorded(t, map[string]stack.Settings{"activepieces": {Version: "0.95.0"}})
	if code, _, errOut := run("config", "create", "--force"); code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut)
	}
	want := "services:\n  activepieces:\n    credentials:\n      password: Secret-pass1!\n    flows: ./aflows\n"
	if got := readConfig(t, dir); got != want {
		t.Errorf("file = %q, want %q", got, want)
	}
}

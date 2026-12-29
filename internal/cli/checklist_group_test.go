package cli

import (
	"io"
	"reflect"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/catalog"
)

const (
	arrowRight = "\x1b[C"
	arrowLeft  = "\x1b[D"
)

// aiSvcs are postgres and redis followed by n8n, which the catalog puts in the AI Agents group.
func aiSvcs(t *testing.T) []catalog.Service {
	t.Helper()
	var out []catalog.Service
	for _, s := range catalog.All() {
		if s.Name == "postgres" || s.Name == "redis" || s.Name == "n8n" {
			out = append(out, s)
		}
	}
	return out
}

// rowsOf are the rows of the last frame, without the cursor column.
func rowsOf(out string) []string {
	var rows []string
	for _, r := range strings.Split(strings.TrimSuffix(lastFrame(out), "\r\n"), "\r\n") {
		rows = append(rows, r)
	}
	return rows
}

func contains(rows []string, want string) bool {
	for _, r := range rows {
		if strings.Contains(r, want) {
			return true
		}
	}
	return false
}

func TestN8NAndActivepiecesAreInTheAIAgentsGroupOfTheCatalog(t *testing.T) {
	for _, s := range catalog.All() {
		if want := map[bool]string{true: "AI Agents"}[s.Name == "n8n" || s.Name == "activepieces"]; s.Group != want {
			t.Errorf("%s: group = %q, want %q", s.Name, s.Group, want)
		}
	}
}

func TestTheAIAgentsGroupIsACollapsedRowAfterTheOtherServices(t *testing.T) { // AC34
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{"\r"}}, &out, catalog.All(), 200, nil)
	rows := rowsOf(out.String())
	if last := rows[len(rows)-1]; !strings.HasSuffix(strings.TrimRight(last, " "), "▸ AI Agents") || strings.Contains(last, "[") {
		t.Errorf("last row = %q", last)
	}
	if contains(rows, "n8n") {
		t.Errorf("n8n is shown with the group collapsed: %q", rows)
	}
	// Every other service keeps its place, in catalog order.
	var want []string
	for _, s := range catalog.All() {
		if s.Group == "" {
			want = append(want, s.Name)
		}
	}
	for i, name := range want {
		if !strings.Contains(rows[i+1], "[ ] "+name+" ") {
			t.Errorf("row %d = %q, want %s", i+1, rows[i+1], name)
		}
	}
	if len(rows) != len(want)+2 {
		t.Errorf("%d rows, want header, %d services and the group", len(rows), len(want))
	}
}

func TestRightArrowOrSpaceOnTheGroupOpensItAndLeftArrowClosesIt(t *testing.T) { // AC34
	svcs := aiSvcs(t)
	for name, keys := range map[string][]string{
		"right arrow": {arrowDown, arrowDown, arrowRight, "\r"},
		"space":       {arrowDown, arrowDown, " ", "\r"},
	} {
		var out strings.Builder
		names, _, _ := runChecklist(&keyReader{keys: keys}, &out, svcs, 100, nil)
		rows := rowsOf(out.String())
		if !contains(rows, "▾ AI Agents") || !contains(rows, "    [ ] n8n ") || contains(rows, "▸ AI Agents") || len(names) != 0 {
			t.Errorf("%s: names=%v rows=%q", name, names, rows)
		}
	}
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{arrowDown, arrowDown, arrowRight, arrowLeft, "\r"}}, &out, svcs, 100, nil)
	if rows := rowsOf(out.String()); !contains(rows, "▸ AI Agents") || contains(rows, "n8n") {
		t.Errorf("left arrow: rows=%q", rows)
	}
	out.Reset()
	runChecklist(&keyReader{keys: []string{arrowDown, arrowDown, " ", " ", "\r"}}, &out, svcs, 100, nil)
	if rows := rowsOf(out.String()); !contains(rows, "▸ AI Agents") {
		t.Errorf("space twice: rows=%q", rows)
	}
}

func TestTheGroupRowIsNeverTicked(t *testing.T) { // AC34
	svcs := aiSvcs(t)
	names, subs, _ := runChecklist(&keyReader{keys: []string{arrowDown, arrowDown, " ", " ", "\r"}}, io.Discard, svcs, 100, nil)
	if len(names) != 0 || len(subs) != 0 {
		t.Errorf("names=%v subs=%v", names, subs)
	}
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{arrowDown, arrowDown, " ", "\r"}}, &out, svcs, 100, nil)
	for _, r := range rowsOf(out.String()) {
		if strings.Contains(r, "AI Agents") && strings.Contains(r, "[") {
			t.Errorf("group row has a checkbox: %q", r)
		}
	}
}

func TestUpAndDownSkipTheRowsOfACollapsedGroup(t *testing.T) { // AC34
	svcs := aiSvcs(t)
	// Down from redis lands on the group, and down again stays there: n8n is hidden.
	_, _, err := runChecklist(&keyReader{keys: []string{arrowDown, arrowDown, arrowDown, arrowDown, " ", "\r"}}, io.Discard, svcs, 100, nil)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	names, _, _ := runChecklist(&keyReader{keys: []string{arrowDown, arrowDown, arrowDown, " ", "\r"}}, &out, svcs, 100, nil)
	if len(names) != 0 || !contains(rowsOf(out.String()), "▾ AI Agents") {
		t.Errorf("names=%v rows=%q: space on the group opens it, whatever the downs before", names, rowsOf(out.String()))
	}
	// Opened, the cursor goes down onto n8n; closed again it skips it.
	out.Reset()
	names, _, _ = runChecklist(&keyReader{keys: []string{arrowDown, arrowDown, arrowRight, arrowDown, " ", "\r"}}, &out, svcs, 100, nil)
	if !reflect.DeepEqual(names, []string{"n8n"}) {
		t.Errorf("names = %v, want n8n checked by the space under the opened group", names)
	}
	names, _, _ = runChecklist(&keyReader{keys: []string{arrowDown, arrowDown, arrowRight, arrowLeft, arrowDown, arrowUp, " ", "\r"}}, io.Discard, svcs, 100, nil)
	if !reflect.DeepEqual(names, []string{"redis"}) {
		t.Errorf("names = %v, want redis: up from the closed group goes to it", names)
	}
}

func TestACollapsedGroupKeepsItsTicksAndShowsHowManyAreSelected(t *testing.T) { // AC35
	svcs := aiSvcs(t)
	keys := []string{arrowDown, arrowDown, arrowRight, arrowDown, " ", arrowUp, arrowLeft}
	var out strings.Builder
	names, subs, _ := runChecklist(&keyReader{keys: append(keys, "\r")}, &out, svcs, 100, nil)
	if !contains(rowsOf(out.String()), "▸ AI Agents (1 selected)") {
		t.Errorf("rows = %q", rowsOf(out.String()))
	}
	if !reflect.DeepEqual(names, []string{"n8n"}) || !reflect.DeepEqual(subs, map[string][]string{"database:sqlite": {"n8n"}}) {
		t.Errorf("names=%v subs=%v: confirming starts n8n with its ticked rows", names, subs)
	}
	// Opened again, n8n and its rows are as they were.
	out.Reset()
	runChecklist(&keyReader{keys: append(keys, arrowRight, "\r")}, &out, svcs, 100, nil)
	rows := rowsOf(out.String())
	if !contains(rows, "▾ AI Agents") || contains(rows, "selected") || !contains(rows, "[x] n8n") || !contains(rows, "(x) use the internal SQLite database") {
		t.Errorf("rows = %q", rows)
	}
}

// openN8N moves to n8n under the opened group and checks it.
var openN8N = []string{arrowDown, arrowDown, arrowRight, arrowDown, " "}

func TestCheckingN8NShowsItsDatabaseChoiceAndQueueModeRightUnderIt(t *testing.T) { // AC36
	var out strings.Builder
	names, subs, _ := runChecklist(&keyReader{keys: append(openN8N, "\r")}, &out, aiSvcs(t), 120, nil)
	rows := rowsOf(out.String())
	var at int
	for i, r := range rows {
		if strings.Contains(r, "[x] n8n") {
			at = i
		}
	}
	want := []string{"        (x) use the internal SQLite database", "        ( ) use the PostgreSQL database", "        [ ] queue mode with Redis workers"}
	if at == 0 || len(rows) < at+4 {
		t.Fatalf("rows = %q", rows)
	}
	for i, w := range want {
		if got := strings.TrimLeft(rows[at+1+i], " >"); got != strings.TrimLeft(w, " ") || !strings.HasSuffix(rows[at+1+i], strings.TrimLeft(w, " ")) {
			t.Errorf("row under n8n %d = %q, want %q", i, rows[at+1+i], w)
		}
		if indent := len(rows[at+1+i]) - len(strings.TrimLeft(rows[at+1+i], " >")); indent != 8 && !strings.HasPrefix(rows[at+1+i], ">") {
			t.Errorf("row %q is indented %d, want 8", rows[at+1+i], indent)
		}
	}
	if !reflect.DeepEqual(names, []string{"n8n"}) || !reflect.DeepEqual(subs, map[string][]string{"database:sqlite": {"n8n"}}) {
		t.Errorf("names=%v subs=%v", names, subs)
	}
}

func TestPickingPostgreSQLForN8NChecksPostgres(t *testing.T) { // AC36
	keys := append(append([]string{}, openN8N...), arrowDown, arrowDown, " ", "\r")
	names, subs, _ := runChecklist(&keyReader{keys: keys}, io.Discard, aiSvcs(t), 120, nil)
	if !reflect.DeepEqual(names, []string{"postgres", "n8n"}) || !reflect.DeepEqual(subs, map[string][]string{"database:postgres": {"n8n"}}) {
		t.Errorf("names=%v subs=%v", names, subs)
	}
}

func TestTickingQueueModePicksPostgreSQLAndChecksPostgresAndRedis(t *testing.T) { // AC36
	keys := append(append([]string{}, openN8N...), arrowDown, arrowDown, arrowDown, " ", "\r")
	names, subs, _ := runChecklist(&keyReader{keys: keys}, io.Discard, aiSvcs(t), 120, nil)
	if !reflect.DeepEqual(names, []string{"postgres", "redis", "n8n"}) {
		t.Errorf("names = %v", names)
	}
	if !reflect.DeepEqual(subs, map[string][]string{"database:postgres": {"n8n"}, "queue": {"n8n"}}) {
		t.Errorf("subs = %v", subs)
	}
}

func TestTickingQueueModeLeavesPostgresAndRedisAloneWhenCheckedOrRunning(t *testing.T) { // AC36
	// Checked already: postgres and redis rows above n8n are ticked first.
	keys := []string{" ", arrowDown, arrowDown, " ", arrowDown, arrowRight, arrowDown, " ", arrowDown, arrowDown, arrowDown, " ", "\r"}
	names, _, _ := runChecklist(&keyReader{keys: keys}, io.Discard, aiSvcs(t), 120, nil)
	if !reflect.DeepEqual(names, []string{"postgres", "redis", "n8n"}) {
		t.Errorf("names = %v", names)
	}
	// Running: they are not checked.
	keys = append(append([]string{}, openN8N...), arrowDown, arrowDown, arrowDown, " ", "\r")
	names, subs, _ := runChecklist(&keyReader{keys: keys}, io.Discard, aiSvcs(t), 120, map[string]bool{"postgres": true, "redis": true})
	if !reflect.DeepEqual(names, []string{"n8n"}) || !reflect.DeepEqual(subs["queue"], []string{"n8n"}) || !reflect.DeepEqual(subs["database:postgres"], []string{"n8n"}) {
		t.Errorf("names=%v subs=%v", names, subs)
	}
}

func TestPickingSQLiteAfterQueueModeUnticksQueueMode(t *testing.T) { // AC36
	keys := append(append([]string{}, openN8N...), arrowDown, arrowDown, arrowDown, " ", arrowUp, arrowUp, " ", "\r")
	_, subs, _ := runChecklist(&keyReader{keys: keys}, io.Discard, aiSvcs(t), 120, nil)
	if _, queued := subs["queue"]; queued || !reflect.DeepEqual(subs["database:sqlite"], []string{"n8n"}) {
		t.Errorf("subs = %v", subs)
	}
}

func TestUncheckingN8NHidesItsRowsAndClearsTheirTicks(t *testing.T) { // AC36
	keys := append(append([]string{}, openN8N...), arrowDown, arrowDown, arrowDown, " ", arrowUp, arrowUp, arrowUp, " ")
	var out strings.Builder
	names, subs, _ := runChecklist(&keyReader{keys: append(keys, "\r")}, &out, aiSvcs(t), 120, nil)
	rows := rowsOf(out.String())
	if contains(rows, "SQLite") || contains(rows, "queue mode") || !contains(rows, "[ ] n8n") {
		t.Errorf("rows = %q", rows)
	}
	if !reflect.DeepEqual(names, []string{"postgres", "redis"}) || len(subs) != 0 {
		t.Errorf("names=%v subs=%v: the checks of postgres and redis stay, n8n's ticks go", names, subs)
	}
	// Checked again, it starts over with SQLite.
	_, subs, _ = runChecklist(&keyReader{keys: append(keys, " ", "\r")}, io.Discard, aiSvcs(t), 120, nil)
	if !reflect.DeepEqual(subs, map[string][]string{"database:sqlite": {"n8n"}}) {
		t.Errorf("subs = %v", subs)
	}
}

func TestN8NHasNoRowsForWorkersOrWorkflows(t *testing.T) { // AC36
	var labels []string
	for _, o := range subOptions(aiSvcs(t)[2]) {
		labels = append(labels, o.label)
	}
	if !reflect.DeepEqual(labels, []string{"use the internal SQLite database", "use the PostgreSQL database", "queue mode with Redis workers"}) {
		t.Errorf("labels = %q", labels)
	}
}

func TestGroupRowsNeverWrapOnNarrowTerminals(t *testing.T) {
	const width = 24
	var out strings.Builder
	runChecklist(&keyReader{keys: append(openN8N, "\r")}, &out, catalog.All(), width, nil)
	for _, line := range strings.Split(lastFrame(out.String()), "\r\n") {
		if n := len([]rune(line)); n >= width {
			t.Errorf("row is %d columns: %q", n, line)
		}
	}
}

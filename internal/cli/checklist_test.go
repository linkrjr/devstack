package cli

import (
	"io"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/linkrjr/infrastructure/internal/catalog"
)

func TestRunChecklist(t *testing.T) {
	svcs := []catalog.Service{{Name: "a"}, {Name: "b"}, {Name: "c"}}
	const up, down = "\x1b[A", "\x1b[B"
	cases := map[string]struct {
		keys []string
		want []string
	}{
		"toggle two and confirm":    {[]string{" ", down, down, " ", "\r"}, []string{"a", "c"}},
		"toggle off again":          {[]string{" ", " ", "\r"}, nil},
		"nothing checked":           {[]string{"\r"}, nil},
		"cursor clamps at the edge": {[]string{up, " ", down, down, down, down, " ", "\r"}, []string{"a", "c"}},
		"esc cancels":               {[]string{" ", "\x1b"}, nil},
		"ctrl-c cancels":            {[]string{" ", "\x03"}, nil},
		"coalesced keys":            {[]string{" " + down + down + " \r"}, []string{"a", "c"}},
		"coalesced arrows":          {[]string{up + down + down + up + " \r"}, []string{"b"}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, _, err := runChecklist(&keyReader{keys: c.keys}, io.Discard, svcs, 80, nil)
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, %v; want %v", got, err, c.want)
			}
		})
	}
}

// subSvcs has one service with a replication sub-option between two without.
var subSvcs = []catalog.Service{{Name: "a"}, {Name: "b", Replica: &catalog.Replica{}}, {Name: "c"}}

const (
	arrowUp   = "\x1b[A"
	arrowDown = "\x1b[B"
)

func lastFrame(out string) string {
	frames := strings.Split(out, "\x1b[J")
	return frames[len(frames)-1]
}

func TestSubOptionRowAppearsUnderACheckedParent(t *testing.T) { // AC6
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{arrowDown, " ", "\r"}}, &out, subSvcs, 80, nil)
	rows := strings.Split(lastFrame(out.String()), "\r\n")
	if !strings.Contains(rows[1], "[x] b") || !strings.Contains(rows[2], "[ ] setup read-write replication") || !strings.HasPrefix(rows[2], "      [") {
		t.Errorf("sub-row not indented right under b: %q", rows)
	}
	if !strings.Contains(rows[3], "c") {
		t.Errorf("c should follow the sub-row: %q", rows)
	}
}

func TestSubOptionRowIsHiddenUntilTheParentIsChecked(t *testing.T) {
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{"\r"}}, &out, subSvcs, 80, nil)
	if strings.Contains(out.String(), "replication") {
		t.Errorf("sub-row shown with nothing checked: %q", out.String())
	}
}

func TestSubOptionIsACursorStopAndSpaceTogglesIt(t *testing.T) { // AC7
	_, subs, err := runChecklist(&keyReader{keys: []string{arrowDown, " ", arrowDown, " ", "\r"}}, io.Discard, subSvcs, 80, nil)
	if err != nil || !reflect.DeepEqual(subs, map[string][]string{"replica": {"b"}}) {
		t.Errorf("subs = %v, %v", subs, err)
	}
	_, subs, _ = runChecklist(&keyReader{keys: []string{arrowDown, " ", arrowDown, " ", " ", "\r"}}, io.Discard, subSvcs, 80, nil)
	if len(subs) != 0 {
		t.Errorf("untoggled sub-option still ticked: %v", subs)
	}
}

func TestUncheckingTheParentHidesAndClearsItsSubOption(t *testing.T) { // AC7
	keys := []string{arrowDown, " ", arrowDown, " ", arrowUp, " "}
	var out strings.Builder
	names, subs, _ := runChecklist(&keyReader{keys: append(keys, "\r")}, &out, subSvcs, 80, nil)
	if len(names) != 0 || len(subs) != 0 {
		t.Errorf("got %v %v, want nothing", names, subs)
	}
	if strings.Contains(lastFrame(out.String()), "replication") {
		t.Errorf("sub-row still shown: %q", lastFrame(out.String()))
	}
	// Re-checking shows the row unticked.
	out.Reset()
	_, subs, _ = runChecklist(&keyReader{keys: append(keys, " ", "\r")}, &out, subSvcs, 80, nil)
	if len(subs) != 0 || !strings.Contains(lastFrame(out.String()), "[ ] setup read-write replication") {
		t.Errorf("subs=%v frame=%q; want the row back, unticked", subs, lastFrame(out.String()))
	}
}

func TestSubOptionRowsNeverWrapOnNarrowTerminals(t *testing.T) {
	const width = 20
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{arrowDown, " ", "\r"}}, &out, subSvcs, width, nil)
	for _, line := range strings.Split(lastFrame(out.String()), "\r\n") {
		if n := len([]rune(line)); n >= width {
			t.Errorf("row is %d columns: %q", n, line)
		}
	}
}

func TestRunChecklistListsCatalog(t *testing.T) {
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{"\r"}}, &out, catalog.All(), 200, nil)
	// Services in a group are listed once their group is opened.
	for _, s := range catalog.All() {
		if s.Group != "" {
			if !strings.Contains(out.String(), s.Group) {
				t.Errorf("checklist missing the %s group", s.Group)
			}
			continue
		}
		if !strings.Contains(out.String(), s.Name) || !strings.Contains(out.String(), s.Description) {
			t.Errorf("checklist missing %s", s.Name)
		}
	}
}

func TestRunChecklistRowsNeverWrapOnNarrowTerminals(t *testing.T) {
	const width = 40
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{"\r"}}, &out, catalog.All(), width, nil)
	for _, line := range strings.Split(out.String(), "\r\n") {
		if n := len([]rune(line)); n >= width {
			t.Errorf("row is %d columns on a %d-column terminal: %q", n, width, line)
		}
	}
}

// keyReader returns one key per Read, like a terminal does.
type keyReader struct{ keys []string }

func (r *keyReader) Read(p []byte) (int, error) {
	if len(r.keys) == 0 {
		return 0, io.EOF
	}
	n := copy(p, r.keys[0])
	r.keys = r.keys[1:]
	return n, nil
}

func TestInteractiveChooseFailsWithAHintWhenInputIsNotATerminal(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	names, _, err := interactiveChoose(r, io.Discard, nil)
	if names != nil || err == nil || !strings.Contains(err.Error(), "devstack up <service>") {
		t.Errorf("got %v, %v; want a hint to pass service names", names, err)
	}
}

func TestHostSubOptionComesFromTheCatalog(t *testing.T) { // AC6
	svcs := []catalog.Service{{Name: "ollama", Host: &catalog.HostMode{}}}
	var out strings.Builder
	_, subs, err := runChecklist(&keyReader{keys: []string{" ", arrowDown, " ", "\r"}}, &out, svcs, 80, nil)
	if !strings.Contains(lastFrame(out.String()), "[x] use Ollama running on the host") || !reflect.DeepEqual(subs, map[string][]string{"host": {"ollama"}}) {
		t.Errorf("subs=%v err=%v frame=%q", subs, err, lastFrame(out.String()))
	}
}

// dbSvcs has postgres (with replication) above a service that can keep its
// data in its own store or in postgres.
var dbSvcs = []catalog.Service{
	{Name: "postgres", Replica: &catalog.Replica{}},
	{Name: "kc", Databases: []catalog.Database{{Name: "h2", Label: "use H2"}, {Name: "postgres", Label: "use PG", Service: "postgres"}}},
}

func TestDatabaseSubOptionsAreRadioButtonsDefaultingToTheEmbeddedStore(t *testing.T) {
	var out strings.Builder
	names, subs, _ := runChecklist(&keyReader{keys: []string{arrowDown, " ", "\r"}}, &out, dbSvcs, 80, nil)
	frame := lastFrame(out.String())
	if !strings.Contains(frame, "(x) use H2") || !strings.Contains(frame, "( ) use PG") {
		t.Errorf("frame = %q", frame)
	}
	if !reflect.DeepEqual(names, []string{"kc"}) || !reflect.DeepEqual(subs, map[string][]string{"database:h2": {"kc"}}) {
		t.Errorf("names=%v subs=%v", names, subs)
	}
}

func TestPickingTheDatabaseServiceChecksItWithoutReplication(t *testing.T) {
	keys := []string{arrowDown, " ", arrowDown, arrowDown, " ", "\r"}
	names, subs, _ := runChecklist(&keyReader{keys: keys}, io.Discard, dbSvcs, 80, nil)
	if !reflect.DeepEqual(names, []string{"postgres", "kc"}) || !reflect.DeepEqual(subs, map[string][]string{"database:postgres": {"kc"}}) {
		t.Errorf("names=%v subs=%v; want postgres checked, single node", names, subs)
	}
}

func TestPickingTheDatabaseServiceKeepsTheCursorOnTheTickedOption(t *testing.T) {
	// postgres's replication row appears above; up then lands on H2.
	keys := []string{arrowDown, " ", arrowDown, arrowDown, " ", arrowUp, " ", "\r"}
	_, subs, _ := runChecklist(&keyReader{keys: keys}, io.Discard, dbSvcs, 80, nil)
	if !reflect.DeepEqual(subs, map[string][]string{"database:h2": {"kc"}}) {
		t.Errorf("subs=%v; want H2 ticked by the second space", subs)
	}
}

func TestPickingTheDatabaseServiceLeavesItsReplicationAsTicked(t *testing.T) {
	keys := []string{" ", arrowDown, " ", arrowDown, " ", arrowDown, arrowDown, " ", "\r"}
	_, subs, _ := runChecklist(&keyReader{keys: keys}, io.Discard, dbSvcs, 80, nil)
	if !reflect.DeepEqual(subs, map[string][]string{"replica": {"postgres"}, "database:postgres": {"kc"}}) {
		t.Errorf("subs=%v", subs)
	}
}

func TestPickingADatabaseServiceThatIsAlreadyRunningDoesNotCheckIt(t *testing.T) {
	keys := []string{arrowDown, " ", arrowDown, arrowDown, " ", "\r"}
	names, subs, _ := runChecklist(&keyReader{keys: keys}, io.Discard, dbSvcs, 80, map[string]bool{"postgres": true})
	if !reflect.DeepEqual(names, []string{"kc"}) || !reflect.DeepEqual(subs, map[string][]string{"database:postgres": {"kc"}}) {
		t.Errorf("names=%v subs=%v", names, subs)
	}
}

func TestCheckingSupersetShowsASQLiteOrPostgresChoice(t *testing.T) {
	var svcs []catalog.Service
	for _, s := range catalog.All() {
		if s.Name == "postgres" || s.Name == "superset" {
			svcs = append(svcs, s)
		}
	}
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{arrowDown, " ", "\r"}}, &out, svcs, 80, nil)
	frame := lastFrame(out.String())
	if !strings.Contains(frame, "(x) use the internal SQLite database") || !strings.Contains(frame, "( ) use the PostgreSQL database") {
		t.Errorf("frame = %q", frame)
	}
}

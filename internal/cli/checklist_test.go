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
			got, err := runChecklist(&keyReader{keys: c.keys}, io.Discard, svcs, 80)
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, %v; want %v", got, err, c.want)
			}
		})
	}
}

func TestRunChecklistListsCatalog(t *testing.T) {
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{"\r"}}, &out, catalog.All(), 200)
	for _, s := range catalog.All() {
		if !strings.Contains(out.String(), s.Name) || !strings.Contains(out.String(), s.Description) {
			t.Errorf("checklist missing %s", s.Name)
		}
	}
}

func TestRunChecklistRowsNeverWrapOnNarrowTerminals(t *testing.T) {
	const width = 40
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{"\r"}}, &out, catalog.All(), width)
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
	names, err := interactiveChoose(r, io.Discard)
	if names != nil || err == nil || !strings.Contains(err.Error(), "devstack up <service>") {
		t.Errorf("got %v, %v; want a hint to pass service names", names, err)
	}
}

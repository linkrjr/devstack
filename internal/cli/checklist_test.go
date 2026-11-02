package cli

import (
	"io"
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
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got, err := runChecklist(&keyReader{keys: c.keys}, io.Discard, svcs)
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, %v; want %v", got, err, c.want)
			}
		})
	}
}

func TestRunChecklistListsCatalog(t *testing.T) {
	var out strings.Builder
	runChecklist(&keyReader{keys: []string{"\r"}}, &out, catalog.All())
	for _, s := range catalog.All() {
		if !strings.Contains(out.String(), s.Name) || !strings.Contains(out.String(), s.Description) {
			t.Errorf("checklist missing %s", s.Name)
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

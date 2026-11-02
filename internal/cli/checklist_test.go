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

func TestAskReplicas(t *testing.T) {
	svcs := []catalog.Service{
		{Name: "a", Replica: &catalog.Replica{}},
		{Name: "b"},
		{Name: "c", Replica: &catalog.Replica{}},
	}
	all := []string{"a", "b", "c"}
	cases := map[string]struct {
		keys    []string
		names   []string
		want    []string
		ok      bool
		prompts int
	}{
		"enter means no":                  {[]string{"\r", "\r"}, all, nil, true, 2},
		"n means no":                      {[]string{"n", "N"}, all, nil, true, 2},
		"y then enter":                    {[]string{"y", "\r"}, all, []string{"a"}, true, 2},
		"capital Y":                       {[]string{"\r", "Y"}, all, []string{"c"}, true, 2},
		"both yes":                        {[]string{"y", "y"}, all, []string{"a", "c"}, true, 2},
		"coalesced keys":                  {[]string{"y\r"}, all, []string{"a"}, true, 2},
		"other keys are ignored":          {[]string{"x", "\x1b[A", "y", "\r"}, all, []string{"a"}, true, 2},
		"only checked services are asked": {[]string{"y"}, []string{"c", "b"}, []string{"c"}, true, 1},
		"no capable service, no prompt":   {nil, []string{"b"}, nil, true, 0},
		"esc cancels":                     {[]string{"y", "\x1b"}, all, nil, false, 2},
		"ctrl-c cancels":                  {[]string{"\x03"}, all, nil, false, 1},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var out strings.Builder
			got, ok, err := askReplicas(&keyReader{keys: c.keys}, &out, svcs, c.names)
			if err != nil || ok != c.ok || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %v, %v, %v; want %v, %v", got, ok, err, c.want, c.ok)
			}
			if n := strings.Count(out.String(), "with a read replica? [y/N]"); n != c.prompts {
				t.Errorf("asked %d times, want %d: %q", n, c.prompts, out.String())
			}
		})
	}
}

func TestAskReplicasPromptNamesTheService(t *testing.T) {
	var out strings.Builder
	askReplicas(&keyReader{keys: []string{"\r"}}, &out, []catalog.Service{{Name: "postgres", Replica: &catalog.Replica{}}}, []string{"postgres"})
	if want := "Run postgres with a read replica? [y/N]"; !strings.Contains(out.String(), want) {
		t.Errorf("output %q lacks %q", out.String(), want)
	}
}

func TestAskReplicasFailsWhenInputEnds(t *testing.T) {
	_, ok, err := askReplicas(&keyReader{}, io.Discard, []catalog.Service{{Name: "a", Replica: &catalog.Replica{}}}, []string{"a"})
	if ok || err == nil {
		t.Errorf("got ok=%v err=%v, want an error", ok, err)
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
	names, _, err := interactiveChoose(r, io.Discard)
	if names != nil || err == nil || !strings.Contains(err.Error(), "devstack up <service>") {
		t.Errorf("got %v, %v; want a hint to pass service names", names, err)
	}
}

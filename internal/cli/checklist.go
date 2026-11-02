package cli

import (
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/term"

	"github.com/linkrjr/infrastructure/internal/catalog"
)

// interactiveChoose shows the catalog as a checklist and returns the checked
// names; none (cancel or nothing checked) means start nothing.
func interactiveChoose(out io.Writer) ([]string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return nil, errors.New("no services given and no devstack.yaml found, and stdin is not a terminal: run `devstack up <service>...` (see `devstack list`) or add a devstack.yaml")
	}
	old, err := term.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	defer term.Restore(fd, old)
	return runChecklist(os.Stdin, out, catalog.All())
}

// runChecklist reads keys from in: up/down move, space toggles, enter
// confirms, Esc or Ctrl-C cancels. Output assumes a raw terminal (\r\n).
func runChecklist(in io.Reader, out io.Writer, svcs []catalog.Service) ([]string, error) {
	checked := make([]bool, len(svcs))
	cursor, buf := 0, make([]byte, 8)
	fmt.Fprint(out, "Select services (up/down move, space toggles, enter confirms, esc cancels)\r\n")
	for first := true; ; first = false {
		if !first {
			fmt.Fprintf(out, "\x1b[%dA\x1b[J", len(svcs))
		}
		for i, s := range svcs {
			c := ' '
			if checked[i] {
				c = 'x'
			}
			p := ' '
			if i == cursor {
				p = '>'
			}
			fmt.Fprintf(out, "%c [%c] %-10s %s\r\n", p, c, s.Name, s.Description)
		}
		n, err := in.Read(buf)
		if err != nil {
			return nil, err
		}
		switch k := string(buf[:n]); {
		case k == "\x1b[A" && cursor > 0:
			cursor--
		case k == "\x1b[B" && cursor < len(svcs)-1:
			cursor++
		case k == " ":
			checked[cursor] = !checked[cursor]
		case k == "\r" || k == "\n":
			var names []string
			for i, s := range svcs {
				if checked[i] {
					names = append(names, s.Name)
				}
			}
			return names, nil
		case k == "\x03" || k == "\x1b":
			return nil, nil
		}
	}
}

package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"

	"github.com/linkrjr/infrastructure/internal/catalog"
)

// interactiveChoose shows the catalog as a checklist and returns the checked
// names; none (cancel or nothing checked) means start nothing.
func interactiveChoose(in *os.File, out io.Writer) ([]string, error) {
	fd := int(in.Fd())
	if !term.IsTerminal(fd) {
		return nil, errors.New("no services given and no devstack.yaml found, and stdin is not a terminal: run `devstack up <service>...` (see `devstack list`) or add a devstack.yaml")
	}
	old, err := term.MakeRaw(fd)
	if err != nil {
		return nil, err
	}
	defer term.Restore(fd, old)
	width, _, err := term.GetSize(fd)
	if err != nil || width <= 0 {
		width = 80
	}
	return runChecklist(in, out, catalog.All(), width)
}

// fit cuts s to fewer than width columns so a row never wraps and the in-place
// redraw keeps its line count. ponytail: counts runes, not display cells.
func fit(s string, width int) string {
	if r := []rune(s); len(r) >= width {
		return string(r[:max(width-1, 0)])
	}
	return s
}

// runChecklist reads keys from in: up/down move, space toggles, enter
// confirms, Esc or Ctrl-C cancels. Output assumes a raw terminal (\r\n).
func runChecklist(in io.Reader, out io.Writer, svcs []catalog.Service, width int) ([]string, error) {
	checked := make([]bool, len(svcs))
	cursor, buf := 0, make([]byte, 64)
	fmt.Fprint(out, fit("Select services (up/down move, space toggles, enter confirms, esc cancels)", width), "\r\n")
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
			fmt.Fprint(out, fit(fmt.Sprintf("%c [%c] %-10s %s", p, c, s.Name, s.Description), width), "\r\n")
		}
		n, err := in.Read(buf)
		if err != nil {
			return nil, err
		}
		// A read may hold several keys (type-ahead, paste), so handle it as a
		// stream. ponytail: an Esc that arrives split from its arrow sequence
		// (slow SSH) reads as a lone Esc and cancels.
		for k := string(buf[:n]); k != ""; {
			step := 1
			switch {
			case strings.HasPrefix(k, "\x1b[A"):
				step = 3
				cursor = max(cursor-1, 0)
			case strings.HasPrefix(k, "\x1b[B"):
				step = 3
				cursor = min(cursor+1, len(svcs)-1)
			case k[0] == ' ':
				checked[cursor] = !checked[cursor]
			case k[0] == '\r' || k[0] == '\n':
				var names []string
				for i, s := range svcs {
					if checked[i] {
						names = append(names, s.Name)
					}
				}
				return names, nil
			case k[0] == '\x03' || (k[0] == '\x1b' && n == 1):
				return nil, nil
			}
			k = k[step:]
		}
	}
}

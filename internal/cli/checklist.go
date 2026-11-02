package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"golang.org/x/term"

	"github.com/linkrjr/infrastructure/internal/catalog"
)

// interactiveChoose shows the catalog as a checklist, then asks about a read
// replica for each checked service that supports one. It returns the checked
// names and those to run with a replica; no names (cancel or nothing checked)
// means start nothing.
func interactiveChoose(in *os.File, out io.Writer) (names, replicas []string, err error) {
	fd := int(in.Fd())
	if !term.IsTerminal(fd) {
		return nil, nil, errors.New("no services given and no devstack.yaml found, and stdin is not a terminal: run `devstack up <service>...` (see `devstack list`) or add a devstack.yaml")
	}
	old, err := term.MakeRaw(fd)
	if err != nil {
		return nil, nil, err
	}
	defer term.Restore(fd, old)
	width, _, err := term.GetSize(fd)
	if err != nil || width <= 0 {
		width = 80
	}
	svcs := catalog.All()
	if names, err = runChecklist(in, out, svcs, width); err != nil || len(names) == 0 {
		return nil, nil, err
	}
	replicas, ok, err := askReplicas(in, out, svcs, names)
	if err != nil || !ok {
		return nil, nil, err
	}
	return names, replicas, nil
}

// askReplicas asks "Run <service> with a read replica? [y/N]" for each checked
// service that supports one and returns those answered y. Enter or n means no;
// ok is false when the user cancelled with Esc or Ctrl-C. Output assumes a raw
// terminal (\r\n).
func askReplicas(in io.Reader, out io.Writer, svcs []catalog.Service, names []string) (replicas []string, ok bool, err error) {
	buf, pending := make([]byte, 64), ""
	for _, s := range svcs {
		if s.Replica == nil || !slices.Contains(names, s.Name) {
			continue
		}
		fmt.Fprintf(out, "Run %s with a read replica? [y/N] ", s.Name)
		answer := ""
		for answer == "" {
			if pending == "" {
				n, err := in.Read(buf)
				if err != nil {
					return nil, false, err
				}
				pending = string(buf[:n])
				if pending == "\x1b" {
					pending = "\x03" // a lone Esc cancels, as in the checklist
				}
			}
			k := pending[0]
			pending = pending[1:]
			switch {
			case k == '\x03':
				fmt.Fprint(out, "\r\n")
				return nil, false, nil
			case k == 'y' || k == 'Y':
				answer = "y"
				replicas = append(replicas, s.Name)
			case k == 'n' || k == 'N' || k == '\r' || k == '\n':
				answer = "N"
			case k == '\x1b': // an arrow key or other escape sequence: ignore it
				pending = strings.TrimPrefix(pending, "[")
				if pending != "" {
					pending = pending[1:]
				}
			}
		}
		fmt.Fprint(out, answer, "\r\n")
	}
	return replicas, true, nil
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

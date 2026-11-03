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

// subOption is a choice shown under a service once the service is checked.
// key groups the services that ticked it in the map interactiveChoose returns.
type subOption struct{ key, label string }

// subOptions are the options a service offers, driven by its catalog entry.
func subOptions(s catalog.Service) []subOption {
	var subs []subOption
	if s.Replica != nil {
		subs = append(subs, subOption{"replica", "setup read-write replication"})
	}
	if s.Host != nil {
		subs = append(subs, subOption{"host", "use " + strings.ToUpper(s.Name[:1]) + s.Name[1:] + " running on the host"})
	}
	return subs
}

// interactiveChoose shows the catalog as a checklist with sub-options under
// each checked service. It returns the checked names and, per sub-option key,
// the services that ticked it; no names (cancel or nothing checked) means
// start nothing.
func interactiveChoose(in *os.File, out io.Writer) (names []string, subs map[string][]string, err error) {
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

// row is one checklist line: a service (sub == nil) or one of its sub-options.
type row struct {
	svc int
	sub *subOption
}

// visibleRows lists each service, with its sub-options under it when checked.
func visibleRows(svcs []catalog.Service, checked []bool) []row {
	var rows []row
	for i, s := range svcs {
		rows = append(rows, row{svc: i})
		if checked[i] {
			for _, o := range subOptions(s) {
				rows = append(rows, row{i, &o})
			}
		}
	}
	return rows
}

// runChecklist reads keys from in: up/down move, space toggles, enter
// confirms, Esc or Ctrl-C cancels. Output assumes a raw terminal (\r\n).
// Sub-options are cursor stops under a checked service; unchecking the service
// hides them and clears their ticks.
func runChecklist(in io.Reader, out io.Writer, svcs []catalog.Service, width int) ([]string, map[string][]string, error) {
	checked := make([]bool, len(svcs))
	ticked := map[[2]string]bool{} // {service, sub key}
	cursor, drawn, buf := 0, 0, make([]byte, 64)
	fmt.Fprint(out, fit("Select services (up/down move, space toggles, enter confirms, esc cancels)", width), "\r\n")
	for {
		rows := visibleRows(svcs, checked)
		if drawn > 0 {
			fmt.Fprintf(out, "\x1b[%dA\x1b[J", drawn)
		}
		drawn = len(rows)
		for i, r := range rows {
			c, p, name, text := ' ', ' ', svcs[r.svc].Name, ""
			if i == cursor {
				p = '>'
			}
			if r.sub == nil {
				if checked[r.svc] {
					c = 'x'
				}
				text = fmt.Sprintf("%c [%c] %-10s %s", p, c, name, svcs[r.svc].Description)
			} else {
				if ticked[[2]string{name, r.sub.key}] {
					c = 'x'
				}
				text = fmt.Sprintf("%c     [%c] %s", p, c, r.sub.label)
			}
			fmt.Fprint(out, fit(text, width), "\r\n")
		}
		n, err := in.Read(buf)
		if err != nil {
			return nil, nil, err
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
				cursor = min(cursor+1, len(rows)-1)
			case k[0] == ' ':
				r := rows[cursor]
				if r.sub != nil {
					key := [2]string{svcs[r.svc].Name, r.sub.key}
					ticked[key] = !ticked[key]
					break
				}
				checked[r.svc] = !checked[r.svc]
				// The cursor is on the parent, so it stays valid when the sub-rows
				// hide; unchecking also clears their ticks.
				for _, o := range subOptions(svcs[r.svc]) {
					delete(ticked, [2]string{svcs[r.svc].Name, o.key})
				}
				rows = visibleRows(svcs, checked)
			case k[0] == '\r' || k[0] == '\n':
				var names []string
				subs := map[string][]string{}
				for i, s := range svcs {
					if !checked[i] {
						continue
					}
					names = append(names, s.Name)
					for _, o := range subOptions(s) {
						if ticked[[2]string{s.Name, o.key}] {
							subs[o.key] = append(subs[o.key], s.Name)
						}
					}
				}
				return names, subs, nil
			case k[0] == '\x03' || (k[0] == '\x1b' && n == 1):
				return nil, nil, nil
			}
			k = k[step:]
		}
	}
}

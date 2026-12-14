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

// subOption is a choice shown under a service once the service is checked.
// key groups the services that ticked it in the map interactiveChoose returns.
// Options sharing a group are radio buttons: exactly one is ticked, the
// first when the service is checked. Ticking an option with needs checks
// that service too, unless it is already running.
type subOption struct{ key, label, group, needs string }

// databaseKey is the sub-option key of a service's database choice.
func databaseKey(name string) string { return "database:" + name }

// cloudKey is the sub-option key of floci's cloud choice.
func cloudKey(cloud string) string { return "cloud:" + cloud }

// subOptions are the options a service offers, driven by its catalog entry.
func subOptions(s catalog.Service) []subOption {
	var subs []subOption
	if s.Cloud != "" {
		for _, c := range catalog.Clouds() {
			subs = append(subs, subOption{key: cloudKey(c.Name), label: c.Label, group: "cloud"})
		}
		subs = append(subs, subOption{key: "multi_region", label: "run two regions"})
	}
	if s.Replica != nil {
		subs = append(subs, subOption{key: "replica", label: "setup read-write replication"})
	}
	if s.Host != nil {
		subs = append(subs, subOption{key: "host", label: "use " + strings.ToUpper(s.Name[:1]) + s.Name[1:] + " running on the host"})
	}
	for _, d := range s.Databases {
		subs = append(subs, subOption{databaseKey(d.Name), d.Label, "database", d.Service})
	}
	if s.Cache != nil {
		subs = append(subs, subOption{key: "cache", label: s.Cache.Label, needs: s.Cache.Service})
	}
	return subs
}

// interactiveChoose shows the catalog as a checklist with sub-options under
// each checked service. It returns the checked names and, per sub-option key,
// the services that ticked it; no names (cancel or nothing checked) means
// start nothing. running names the services the project already runs.
func interactiveChoose(in *os.File, out io.Writer, running map[string]bool) (names []string, subs map[string][]string, err error) {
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
	return runChecklist(in, out, catalog.All(), width, running)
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
// hides them and clears their ticks. A sub-option that needs a service not in
// running checks that service.
func runChecklist(in io.Reader, out io.Writer, svcs []catalog.Service, width int, running map[string]bool) ([]string, map[string][]string, error) {
	checked := make([]bool, len(svcs))
	ticked := map[[2]string]bool{} // {service, sub key}
	// toggle checks or unchecks service i; unchecking clears its sub-option
	// ticks, and checking ticks the first option of each group.
	toggle := func(i int) {
		checked[i] = !checked[i]
		groups := map[string]bool{}
		for _, o := range subOptions(svcs[i]) {
			delete(ticked, [2]string{svcs[i].Name, o.key})
			if checked[i] && o.group != "" && !groups[o.group] {
				groups[o.group] = true
				ticked[[2]string{svcs[i].Name, o.key}] = true
			}
		}
	}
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
				box := "[%c]"
				if r.sub.group != "" {
					box = "(%c)"
				}
				text = fmt.Sprintf("%c     "+box+" %s", p, c, r.sub.label)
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
					if r.sub.group == "" {
						ticked[key] = !ticked[key]
						if !ticked[key] {
							break
						}
					} else {
						for _, o := range subOptions(svcs[r.svc]) {
							if o.group == r.sub.group {
								delete(ticked, [2]string{svcs[r.svc].Name, o.key})
							}
						}
						ticked[key] = true
					}
					if j := slices.IndexFunc(svcs, func(s catalog.Service) bool { return s.Name == r.sub.needs }); j >= 0 && !checked[j] && !running[r.sub.needs] {
						toggle(j)
						// Rows above may have appeared; stay on the ticked option.
						rows = visibleRows(svcs, checked)
						cursor = slices.IndexFunc(rows, func(o row) bool { return o.svc == r.svc && o.sub != nil && o.sub.key == r.sub.key })
					}
					break
				}
				// The cursor is on the parent, so it stays valid when the sub-rows hide.
				toggle(r.svc)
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

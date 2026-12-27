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
// that service too, unless it is already running; one with picks also ticks the
// option of that key, which is then the only one of its group that keeps it
// ticked.
type subOption struct{ key, label, group, needs, picks string }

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
		subs = append(subs, subOption{key: databaseKey(d.Name), label: d.Label, group: "database", needs: d.Service})
	}
	if s.Cache != nil {
		subs = append(subs, subOption{key: "cache", label: s.Cache.Label, needs: s.Cache.Service})
	}
	if s.Queue != nil {
		subs = append(subs, subOption{key: "queue", label: s.Queue.Label, needs: s.Queue.Service, picks: databaseKey(s.Queue.Database)})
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

// groupOpen is the row text's marker of a group that is open, and shut.
const (
	groupOpen = "▾"
	groupShut = "▸"
)

// row is one checklist line: a service (sub == nil), one of its sub-options, or
// the heading of a group of services (group is its name, svc is -1).
type row struct {
	svc   int
	sub   *subOption
	group string
}

// visibleRows lists each service that is in no group, with its sub-options
// under it when checked, then each group's heading and, when the group is open,
// its services the same way.
func visibleRows(svcs []catalog.Service, checked []bool, open map[string]bool) []row {
	var rows, groupRows []row
	var groups []string
	service := func(into *[]row, i int) {
		*into = append(*into, row{svc: i})
		if checked[i] {
			for _, o := range subOptions(svcs[i]) {
				*into = append(*into, row{svc: i, sub: &o})
			}
		}
	}
	for i, s := range svcs {
		switch {
		case s.Group == "":
			service(&rows, i)
		case !slices.Contains(groups, s.Group):
			groups = append(groups, s.Group)
		}
	}
	for _, g := range groups {
		groupRows = append(groupRows, row{svc: -1, group: g})
		if open[g] {
			for i, s := range svcs {
				if s.Group == g {
					service(&groupRows, i)
				}
			}
		}
	}
	return append(rows, groupRows...)
}

// runChecklist reads keys from in: up/down move, space toggles, enter
// confirms, Esc or Ctrl-C cancels. Output assumes a raw terminal (\r\n).
// Sub-options are cursor stops under a checked service; unchecking the service
// hides them and clears their ticks. A sub-option that needs a service not in
// running checks that service. A group of services is one row that right arrow
// or space opens and left arrow closes; it starts closed and keeps the ticks of
// the services in it while closed.
func runChecklist(in io.Reader, out io.Writer, svcs []catalog.Service, width int, running map[string]bool) ([]string, map[string][]string, error) {
	checked := make([]bool, len(svcs))
	open := map[string]bool{}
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
	// tick ticks option o of service i, a radio button instead of the others of
	// its group, then does what it asks: picks another option and checks the
	// service it needs unless that is running.
	var tick func(i int, o subOption)
	tick = func(i int, o subOption) {
		name, opts := svcs[i].Name, subOptions(svcs[i])
		if o.group != "" {
			for _, p := range opts {
				if p.group == o.group {
					delete(ticked, [2]string{name, p.key})
				}
			}
			// An option that picked one of this group's, and not this one, no longer holds.
			for _, p := range opts {
				if t := slices.IndexFunc(opts, func(q subOption) bool { return q.key == p.picks }); p.picks != "" && p.picks != o.key && t >= 0 && opts[t].group == o.group {
					delete(ticked, [2]string{name, p.key})
				}
			}
		}
		ticked[[2]string{name, o.key}] = true
		if j := slices.IndexFunc(opts, func(p subOption) bool { return o.picks != "" && p.key == o.picks }); j >= 0 {
			tick(i, opts[j])
		}
		if j := slices.IndexFunc(svcs, func(s catalog.Service) bool { return s.Name == o.needs }); j >= 0 && !checked[j] && !running[o.needs] {
			toggle(j)
		}
	}
	count := func(group string) (n int) {
		for i, s := range svcs {
			if s.Group == group && checked[i] {
				n++
			}
		}
		return n
	}
	cursor, drawn, buf := 0, 0, make([]byte, 64)
	fmt.Fprint(out, fit("Select services (up/down move, space toggles, enter confirms, esc cancels)", width), "\r\n")
	for {
		rows := visibleRows(svcs, checked, open)
		if drawn > 0 {
			fmt.Fprintf(out, "\x1b[%dA\x1b[J", drawn)
		}
		drawn = len(rows)
		for i, r := range rows {
			p := ' '
			if i == cursor {
				p = '>'
			}
			var text string
			switch {
			case r.group != "":
				mark, selected := groupShut, ""
				if open[r.group] {
					mark = groupOpen
				} else if n := count(r.group); n > 0 {
					selected = fmt.Sprintf(" (%d selected)", n)
				}
				text = fmt.Sprintf("%c%s %s%s", p, mark, r.group, selected)
			case r.sub == nil:
				c, name := ' ', svcs[r.svc].Name
				if checked[r.svc] {
					c = 'x'
				}
				text = fmt.Sprintf("%c %s[%c] %-10s %s", p, indent(svcs[r.svc]), c, name, svcs[r.svc].Description)
			default:
				c := ' '
				if ticked[[2]string{svcs[r.svc].Name, r.sub.key}] {
					c = 'x'
				}
				box := "[%c]"
				if r.sub.group != "" {
					box = "(%c)"
				}
				text = fmt.Sprintf("%c     "+indent(svcs[r.svc])+box+" %s", p, c, r.sub.label)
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
			case strings.HasPrefix(k, "\x1b[C"), strings.HasPrefix(k, "\x1b[D"):
				step = 3
				if g := rows[cursor].group; g != "" {
					open[g] = k[2] == 'C'
					// The cursor is on the heading, so it stays valid when the rows below change.
					rows = visibleRows(svcs, checked, open)
				}
			case k[0] == ' ':
				r := rows[cursor]
				switch {
				case r.group != "":
					open[r.group] = !open[r.group]
					rows = visibleRows(svcs, checked, open)
				case r.sub != nil:
					key := [2]string{svcs[r.svc].Name, r.sub.key}
					if r.sub.group == "" && ticked[key] {
						delete(ticked, key)
						break
					}
					tick(r.svc, *r.sub)
					// Rows above may have appeared; stay on the ticked option.
					rows = visibleRows(svcs, checked, open)
					cursor = slices.IndexFunc(rows, func(o row) bool { return o.svc == r.svc && o.sub != nil && o.sub.key == r.sub.key })
				default:
					// The cursor is on the parent, so it stays valid when the sub-rows hide.
					toggle(r.svc)
					rows = visibleRows(svcs, checked, open)
				}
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

// indent is the extra space before the rows of a service that is in a group.
func indent(s catalog.Service) string {
	if s.Group == "" {
		return ""
	}
	return "  "
}

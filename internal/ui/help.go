package ui

import (
	"fmt"
	"strings"

	"github.com/allisonhere/rigwatch/internal"
)

type helpEntry struct {
	keys string
	desc string
}

type helpGroup struct {
	title   string
	entries []helpEntry
}

// helpGroups is the single source of truth for the keybinding overlay. Keep it in
// sync with the handlers in update.go — the footers and this table are the only
// places keys are documented.
func helpGroups() []helpGroup {
	return []helpGroup{
		{"Host list", []helpEntry{
			{"↑/↓", "move cursor"},
			{"space", "toggle host selection"},
			{"enter", "monitor selected hosts"},
			{"/", "filter hosts"},
			{"a / e / d", "add / edit / delete host"},
			{"i", "install SSH key on host"},
			{"o", "open settings"},
		}},
		{"Single host", []helpEntry{
			{"v", "display-mode picker"},
			{"n", "next host"},
			{"t", "overview"},
			{"g", "grid view"},
			{"e", "event timeline"},
			{"z", "calm mode (dim healthy hosts)"},
			{"y", "cycle style"},
			{"s", "open shell (ssh)"},
			{"c", "back to host list"},
		}},
		{"Grid / Dual", []helpEntry{
			{"v", "display-mode picker"},
			{"n / p", "next / previous page"},
			{"tab / shift+tab", "move focus"},
			{"[ / ]", "cycle focused host theme"},
			{"w", "save layout"},
			{"t / g / esc", "back to dashboard"},
		}},
		{"Timeline", []helpEntry{
			{"↑/↓  pgup/pgdn", "scroll"},
			{"f", "filter by host"},
			{"e / esc", "back"},
		}},
		{"Settings", []helpEntry{
			{"↑/↓", "move between fields"},
			{"←/→", "change an option"},
			{"enter", "save"},
			{"esc", "cancel"},
		}},
		{"Anywhere", []helpEntry{
			{"?", "toggle this help"},
			{"q", "quit"},
		}},
	}
}

// splitColumns deals items of the given heights into count columns in order,
// moving on to the next column once one holds its share of the rows. It returns
// the item indices in each column.
func splitColumns(heights []int, count int) [][]int {
	total := 0
	for _, h := range heights {
		total += h
	}
	share := (total + count - 1) / count
	columns := make([][]int, 0, count)
	var column []int
	used := 0
	for i, h := range heights {
		if len(column) > 0 && used+h > share && len(columns) < count-1 {
			columns = append(columns, column)
			column, used = nil, 0
		}
		column = append(column, i)
		used += h
	}
	return append(columns, column)
}

func (m Model) renderHelp() string {
	var b strings.Builder
	b.WriteString(renderHeroHeader("RIGWATCH // HELP", heroInfo{
		Stats: []string{"v" + internal.ShortVersion()},
		Keys:  []keyHint{{Key: "?", Label: "or esc to close"}},
	}, m.width, m.animationFrame))
	b.WriteString("\n\n")

	// Stacked in one column the groups are taller than most terminals, and the
	// overlay does not scroll, so the last groups could not be read at all. Use
	// the fewest columns that fit the height, as fewer columns leave each one
	// more room for the descriptions.
	groups := helpGroups()
	heights := make([]int, len(groups))
	for i, group := range groups {
		heights[i] = len(group.entries) + 2
	}
	const header = 4
	var columns [][]int
	for count := 1; count <= 3; count++ {
		if count > 1 && (m.width-(count-1)*2)/count < 36 {
			break
		}
		columns = splitColumns(heights, count)
		tallest := 0
		for _, col := range columns {
			used := 0
			for _, i := range col {
				used += heights[i]
			}
			tallest = max(tallest, used)
		}
		if m.height <= 0 || header+tallest <= m.height {
			break
		}
	}

	width := clampInt((m.width-(len(columns)-1)*2)/len(columns), 36, 64)
	cells := make([]string, len(columns))
	for c, col := range columns {
		panels := make([]string, len(col))
		for p, i := range col {
			body := make([]string, 0, len(groups[i].entries))
			for _, e := range groups[i].entries {
				body = append(body, fmt.Sprintf("%s  %s",
					accentStyle.Render(fmt.Sprintf("%-16s", e.keys)),
					panelTextStyle.Render(e.desc)))
			}
			panels[p] = renderPanel(groups[i].title, strings.Join(body, "\n"), width)
		}
		cells[c] = strings.Join(panels, "\n")
	}
	b.WriteString(joinGridCells(cells))

	out := b.String()
	if m.height > 0 {
		out = clampToHeight(out, m.height)
	}
	return out
}

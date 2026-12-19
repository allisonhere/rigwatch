package ui

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"github.com/allisonhere/rigwatch/internal"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// hostListChromeRows is the number of rows the host picker draws around the
// list itself: the three-line header, a spacer, the panel's two edges, and two
// footer lines (the selection summary and the failed-connection warning). The
// footer is always two lines, blank when it has nothing to say, so the list
// never has to be resized when a selection or a failure appears.
const hostListChromeRows = 8

// hostListPanelWidth is the width of the panel the host list sits in.
func hostListPanelWidth(width int) int {
	return clampInt(width, 40, 120)
}

// resizeHostList fits the list inside its panel for the current terminal size.
func (m *Model) resizeHostList() {
	m.list.SetSize(hostListPanelWidth(m.width)-4, max(1, m.height-hostListChromeRows))
}

// newHostList builds the host picker's list. Its title, status bar and help are
// off: the screen header carries the title and the keys.
func newHostList(items []list.Item) list.Model {
	l := list.New(items, hostDelegate{}, 0, 0)
	// One row for the filter bar whether or not it is showing. The stock title
	// bar is padded to two, and the list only re-paginates on the first typed
	// character, so opening the filter pushed the frame a row past the terminal.
	l.Styles.TitleBar = lipgloss.NewStyle()
	l.SetShowTitle(false)
	l.SetShowStatusBar(false)
	l.SetShowHelp(false)
	l.SetFilteringEnabled(true)
	return l
}

// hostDelegate draws one host per row: cursor bar, selection mark, health dot,
// name, then where it lives.
type hostDelegate struct{}

func (hostDelegate) Height() int                         { return 1 }
func (hostDelegate) Spacing() int                        { return 0 }
func (hostDelegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }

func (hostDelegate) Render(w io.Writer, m list.Model, index int, item list.Item) {
	host, ok := item.(hostItem)
	if !ok {
		return
	}

	nameWidth := 8
	for _, it := range m.VisibleItems() {
		if h, ok := it.(hostItem); ok {
			nameWidth = max(nameWidth, lipgloss.Width(h.host.Name))
		}
	}
	nameWidth = min(nameWidth, 32)

	cursor := index == m.Index()
	bar, nameStyle := "  ", panelTextStyle
	if cursor {
		bar, nameStyle = accentStyle.Render("▌ "), accentStyle
	}
	mark := mutedStyle.Render("·")
	if host.selected {
		mark = successStyle.Render("✓")
	}
	health := " "
	if host.hasTelemetry {
		health = severityGlyph(host.severity)
	}

	row := bar + mark + " " + health + " " +
		nameStyle.Render(fmt.Sprintf("%-*s", nameWidth, truncateVisible(host.host.Name, nameWidth))) +
		"  " + mutedStyle.Render(strings.TrimSpace(host.Description()))
	if host.host.Managed {
		row += mutedStyle.Render(" · managed")
	}
	_, _ = io.WriteString(w, ansi.Truncate(row, m.Width(), "…"))
}

func (m Model) renderHostList() string {
	hero := heroInfo{
		Stats: []string{
			"v" + internal.ShortVersion(),
			fmt.Sprintf("%d hosts", len(m.hosts)),
			fmt.Sprintf("%d selected", len(m.selectedHosts)),
		},
		Keys: []keyHint{
			{Key: "space", Label: "select"}, {Key: "enter", Label: "monitor"}, {Key: "/", Label: "filter"},
			{Key: "a", Label: "add"}, {Key: "e", Label: "edit"}, {Key: "d", Label: "delete"},
			{Key: "i", Label: "install key"}, {Key: "o", Label: "settings"},
			{Key: "?", Label: "help"}, {Key: "q", Label: "quit"},
		},
	}
	if m.list.FilterState() == list.FilterApplied {
		hero.Stats = append(hero.Stats, fmt.Sprintf("filter %q", m.list.FilterValue()))
	}

	// The list keeps its own styles; dress a copy in the active theme.
	l := m.list
	l.FilterInput.PromptStyle = accentStyle
	l.FilterInput.TextStyle = panelTextStyle
	l.Styles.NoItems = mutedStyle
	l.Styles.ActivePaginationDot = accentStyle.SetString("•")
	l.Styles.InactivePaginationDot = emptyBarStyle.SetString("•")
	l.Paginator.ActiveDot = l.Styles.ActivePaginationDot.String()
	l.Paginator.InactiveDot = l.Styles.InactivePaginationDot.String()

	width := max(1, m.width)
	selection := mutedStyle.Render("  nothing selected: enter monitors the highlighted host")
	if len(m.selectedHosts) > 0 {
		names := make([]string, len(m.selectedHosts))
		for i, h := range m.selectedHosts {
			names[i] = h.Name
		}
		selection = successStyle.Render(fmt.Sprintf("  Selected (%d): %s", len(names), strings.Join(names, ", ")))
	}
	failed := ""
	if len(m.failedHosts) > 0 {
		// Sorted: map order changes from frame to frame, and this line is redrawn
		// four times a second.
		details := make([]string, 0, len(m.failedHosts))
		for name, err := range m.failedHosts {
			details = append(details, fmt.Sprintf("%s (%v)", name, err))
		}
		sort.Strings(details)
		failed = warningStyle.Render("  ⚠ Failed to connect: " + strings.Join(details, ", "))
	}

	meta := fmt.Sprintf("%d hosts", len(m.hosts))
	if shown := len(l.VisibleItems()); shown != len(m.hosts) {
		meta = fmt.Sprintf("%d of %d hosts", shown, len(m.hosts))
	}
	return renderHeroHeader("RIGWATCH // HOSTS", hero, m.width, m.animationFrame) + "\n\n" +
		renderPanelMeta("HOSTS", joinMeta(meta), indentBlock(l.View()), hostListPanelWidth(m.width), SevOK) + "\n" +
		ansi.Truncate(selection, width, "…") + "\n" +
		ansi.Truncate(failed, width, "…")
}

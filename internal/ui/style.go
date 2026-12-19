package ui

import "strings"

// A Style decides how things are drawn (panel chrome, header, gauges); a Theme
// decides what color they are. The two are independent, so every palette works
// under every style.

const (
	styleAurora      = "aurora"
	styleClassic     = "classic"
	styleDrift       = "drift"
	defaultStyleName = styleAurora

	// marThemeName is the palette drift was designed around.
	marThemeName = "mar"

	// styleToastFrames is how many animation ticks the "style: x" confirmation
	// stays in the header after a switch.
	styleToastFrames = 40
)

// keyHint is one keybinding advertised in a screen header.
type keyHint struct {
	Key   string
	Label string
	// Focused marks the hint the Tab focus ring is on (grid toolbar).
	Focused bool
}

// heroInfo is what a screen header shows besides its title: status readouts,
// the keys that work on the screen, and transient feedback from the last action.
type heroInfo struct {
	Stats  []string
	Keys   []keyHint
	Status string
}

// subtitle flattens the header info into the single "a  •  b  •  c" line the
// text-only headers draw.
func (h heroInfo) subtitle() string {
	parts := make([]string, 0, len(h.Stats)+len(h.Keys)+1)
	parts = append(parts, h.Stats...)
	for _, k := range h.Keys {
		text := k.Key + " " + k.Label
		if k.Focused {
			text = accentStyle.Render("‹" + text + "›")
		}
		parts = append(parts, text)
	}
	if h.Status != "" {
		parts = append(parts, h.Status)
	}
	return strings.Join(parts, "  •  ")
}

// Style bundles the drawing routines that differ between looks.
type Style struct {
	Name  string
	Blurb string
	// Palette is the theme the style was designed around. Switching styles swaps
	// one style's own palette for the next one's, so the switch reads as a whole
	// new look; a palette the user picked themselves is left alone.
	Palette string
	// Panel draws a titled section, width columns wide and body+2 lines tall.
	// meta is a short readout for the title bar; styles may ignore it.
	Panel func(title, meta, body string, width int, sev Severity) string
	// Tile draws the frame around one host's panels, same size contract as Panel.
	Tile func(title, meta, body string, width int, sev Severity, focused bool) string
	// Hero draws the three-line screen header.
	Hero func(title string, info heroInfo, width, frame int) string
	// Bar draws a value gauge. full/empty are the glyphs the caller would use in
	// the classic look; styles are free to ignore them.
	Bar func(percent float64, width int, t Threshold, full, empty string) string
	// Trend draws a history graph, width columns wide and rows lines tall.
	Trend func(values []float64, width, rows int, t Threshold) string
	// Rich switches the metric panels to their graphical bodies: dials, area
	// graphs, a mirrored network graph and a per-core equalizer.
	Rich bool
}

// activeStyle is the style the non-method render helpers draw with. View()
// publishes the configured style here for the duration of a frame, like
// activeFrame; outside a frame the helpers draw classic.
var (
	activeStyle = classicStyle()
	// activeToast is a short confirmation shown in the header after a switch.
	activeToast string
	// activeNotice is a standing notice for the header (an available update).
	activeNotice string
)

// BuiltInStyles lists the available styles in cycling order.
func BuiltInStyles() []Style {
	return []Style{auroraStyle(), classicStyle(), driftStyle()}
}

func classicStyle() Style {
	return Style{
		Name:    styleClassic,
		Blurb:   "boxed neon panels",
		Palette: classicThemeName,
		Panel: func(title, _, body string, width int, sev Severity) string {
			return classicPanel(title, body, width, sev)
		},
		Tile: plainTile(classicPanel),
		Hero: func(title string, info heroInfo, width, frame int) string {
			return classicHero(title, info.subtitle(), width, frame)
		},
		Bar:   classicBar,
		Trend: classicTrend,
	}
}

// StyleByName returns the named style, or the default one for an unknown name.
func StyleByName(name string) Style {
	styles := BuiltInStyles()
	for _, s := range styles {
		if s.Name == name {
			return s
		}
	}
	return styles[0]
}

// StyleNames lists style names in cycling order.
func StyleNames() []string {
	styles := BuiltInStyles()
	names := make([]string, len(styles))
	for i, s := range styles {
		names[i] = s.Name
	}
	return names
}

func nextStyleName(current string, delta int) string {
	names := StyleNames()
	idx := 0
	for i, name := range names {
		if name == current {
			idx = i
			break
		}
	}
	return names[(idx+delta+len(names))%len(names)]
}

// cycleStyle moves to the next style, persists it, and flashes a confirmation.
func (m *Model) cycleStyle() {
	m.setStyle(nextStyleName(m.settings.Style, 1))
}

func (m *Model) setStyle(name string) {
	prev, next := StyleByName(m.settings.Style), StyleByName(name)
	m.settings.Style = next.Name
	if m.settings.DefaultTheme == prev.Palette {
		m.settings.DefaultTheme = next.Palette
	}
	m.styleToast = "style: " + m.settings.Style
	m.styleToastUntil = m.animationFrame + styleToastFrames
	_ = SaveSettings(m.settings)
}

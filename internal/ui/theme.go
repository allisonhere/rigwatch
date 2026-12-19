package ui

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/allisonhere/rigwatch/internal"
	"github.com/charmbracelet/lipgloss"
)

const (
	// defaultThemeName is the palette a fresh install starts on: the one the
	// aurora style was designed around.
	defaultThemeName = "borealis"
	// classicThemeName is the original neon palette, the classic style's own.
	classicThemeName = "rigwatch"
)

type Theme struct {
	Name     string
	Ink      lipgloss.Color
	Muted    lipgloss.Color
	Accent   lipgloss.Color
	Success  lipgloss.Color
	Warning  lipgloss.Color
	Danger   lipgloss.Color
	PanelBg  lipgloss.Color
	PanelDim lipgloss.Color
	Border   lipgloss.Color
	Title    lipgloss.Color
	TitleBg  lipgloss.Color
	CoolRamp []colorStop
	HeatRamp []colorStop
	// Spectrum is the palette's signature gradient: the colors frame borders and
	// header ribbons sweep through in gradient-drawing styles.
	Spectrum   []colorStop
	FocusColor lipgloss.Color
}

type ThemePreferences struct {
	Hosts map[string]string `json:"hosts"`
}

// builtInThemes is built once: themes are looked up several times per host per
// frame, and rebuilding a dozen palettes for each lookup was pure waste.
var builtInThemes = buildThemes()

// BuiltInThemes lists the available palettes in cycling order.
func BuiltInThemes() []Theme {
	return append([]Theme(nil), builtInThemes...)
}

func buildThemes() []Theme {
	return []Theme{
		// borealis: polar-night indigo under an aurora that runs green through
		// ice blue and violet to pink.
		{
			Name: defaultThemeName, Ink: lipgloss.Color("#eaf2ff"), Muted: lipgloss.Color("#6c7ba8"),
			Accent: lipgloss.Color("#5ef2ff"), Success: lipgloss.Color("#4dffb5"), Warning: lipgloss.Color("#ffb454"), Danger: lipgloss.Color("#ff4d7d"),
			PanelBg: lipgloss.Color("#070b1a"), PanelDim: lipgloss.Color("#1a2340"), Border: lipgloss.Color("#7a6cff"), Title: lipgloss.Color("#ff6ad5"), TitleBg: lipgloss.Color("#121a36"), FocusColor: lipgloss.Color("#5ef2ff"),
			CoolRamp: rampFromColors("#7a6cff", "#5ea8ff", "#5ef2ff", "#eaf2ff"),
			HeatRamp: rampFromColors("#4dffb5", "#f9e55c", "#ff4d7d"),
			Spectrum: rampFromColors("#4dffb5", "#5ef2ff", "#6c8cff", "#b46cff", "#ff6ad5"),
		},
		{
			Name: classicThemeName, Ink: lipgloss.Color("#f8fbff"), Muted: lipgloss.Color("#6f7a99"),
			Accent: lipgloss.Color("#32d9ff"), Success: lipgloss.Color("#27ef9f"), Warning: lipgloss.Color("#ffa62b"), Danger: lipgloss.Color("#ff3b6b"),
			PanelBg: lipgloss.Color("#050711"), PanelDim: lipgloss.Color("#202642"), Border: lipgloss.Color("#7c3aff"), Title: lipgloss.Color("#ff4fc3"), TitleBg: lipgloss.Color("#15112b"), FocusColor: lipgloss.Color("#32d9ff"),
			CoolRamp: cloneRamp(coolRamp), HeatRamp: cloneRamp(heatRamp),
			Spectrum: rampFromColors("#7c3aff", "#ff4fc3", "#32d9ff", "#27ef9f"),
		},
		makeTheme("matrix-pulse", "#d9ffe8", "#5f8f72", "#00ff87", "#3dff9f", "#c8ff4d", "#ff4f6a", "#031007", "#173321", "#00a86b", "#7cffb2", "#052114"),
		makeTheme("ember-ops", "#fff8ee", "#95705f", "#ff8a3d", "#ffbf5f", "#ffd15c", "#ff4d2e", "#140705", "#402018", "#d95c25", "#ffb36b", "#2b1008"),
		makeTheme("arctic-scan", "#f4fbff", "#728a99", "#6ee7ff", "#7dd3fc", "#fde68a", "#fb7185", "#031019", "#183240", "#38bdf8", "#bae6fd", "#082030"),
		makeTheme("amber-crt", "#fff4d6", "#9f8251", "#ffbf3f", "#ffd166", "#f4e06d", "#ff5f3f", "#120d03", "#3c2f12", "#c9972d", "#ffe08a", "#241803"),
		makeTheme("dracula", "#f8f8f2", "#6272a4", "#8be9fd", "#50fa7b", "#f1fa8c", "#ff5555", "#191a21", "#343746", "#bd93f9", "#ff79c6", "#282a36"),
		makeTheme("nord", "#eceff4", "#81a1c1", "#88c0d0", "#a3be8c", "#ebcb8b", "#bf616a", "#121821", "#2e3440", "#5e81ac", "#b48ead", "#1d2530"),
		makeTheme("gruvbox-dark", "#ebdbb2", "#928374", "#83a598", "#b8bb26", "#fabd2f", "#fb4934", "#1d2021", "#3c3836", "#d3869b", "#fe8019", "#282828"),
		makeTheme("solarized-dark", "#eee8d5", "#839496", "#2aa198", "#859900", "#b58900", "#dc322f", "#002b36", "#073642", "#268bd2", "#d33682", "#073642"),
		// mar: warm paper-dark base, one coral accent, sea-glass for healthy. The
		// palette the drift style was designed around.
		makeTheme(marThemeName, "#f3ece2", "#8a8177", "#ff7f6b", "#7fd6b5", "#f0b867", "#ff5c6c", "#14110f", "#2e2823", "#5a4f46", "#f3ece2", "#1d1815"),
		makeTheme("catppuccin-mocha", "#cdd6f4", "#7f849c", "#89dceb", "#a6e3a1", "#f9e2af", "#f38ba8", "#11111b", "#313244", "#cba6f7", "#f5c2e7", "#1e1e2e"),
	}
}

func makeTheme(name, ink, muted, accent, success, warning, danger, panelBg, panelDim, border, title, titleBg string) Theme {
	return Theme{
		Name: name, Ink: lipgloss.Color(ink), Muted: lipgloss.Color(muted), Accent: lipgloss.Color(accent),
		Success: lipgloss.Color(success), Warning: lipgloss.Color(warning), Danger: lipgloss.Color(danger),
		PanelBg: lipgloss.Color(panelBg), PanelDim: lipgloss.Color(panelDim), Border: lipgloss.Color(border), Title: lipgloss.Color(title), TitleBg: lipgloss.Color(titleBg), FocusColor: lipgloss.Color(accent),
		CoolRamp: []colorStop{
			{pos: 0.00, red: hexRed(border), green: hexGreen(border), blue: hexBlue(border)},
			{pos: 0.50, red: hexRed(title), green: hexGreen(title), blue: hexBlue(title)},
			{pos: 1.00, red: hexRed(ink), green: hexGreen(ink), blue: hexBlue(ink)},
		},
		HeatRamp: cloneRamp(heatRamp),
		Spectrum: rampFromColors(lipgloss.Color(border), lipgloss.Color(title), lipgloss.Color(accent), lipgloss.Color(success)),
	}
}

func ThemeByName(name string) Theme {
	for _, theme := range builtInThemes {
		if theme.Name == name {
			return theme
		}
	}
	return builtInThemes[0]
}

func ThemeNames() []string {
	themes := builtInThemes
	names := make([]string, len(themes))
	for i, theme := range themes {
		names[i] = theme.Name
	}
	return names
}

func nextThemeName(current string, delta int) string {
	names := ThemeNames()
	idx := 0
	for i, name := range names {
		if name == current {
			idx = i
			break
		}
	}
	return names[(idx+delta+len(names))%len(names)]
}

func LoadThemePreferences() (ThemePreferences, error) {
	path, err := themePreferencesPath()
	if err != nil {
		return ThemePreferences{Hosts: make(map[string]string)}, err
	}
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return ThemePreferences{Hosts: make(map[string]string)}, nil
	}
	if err != nil {
		return ThemePreferences{Hosts: make(map[string]string)}, err
	}
	var prefs ThemePreferences
	if err := json.Unmarshal(data, &prefs); err != nil {
		return ThemePreferences{Hosts: make(map[string]string)}, err
	}
	if prefs.Hosts == nil {
		prefs.Hosts = make(map[string]string)
	}
	return prefs, nil
}

func SaveThemePreferences(prefs ThemePreferences) error {
	path, err := themePreferencesPath()
	if err != nil {
		return err
	}
	if prefs.Hosts == nil {
		prefs.Hosts = make(map[string]string)
	}
	data, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0600)
}

func themePreferencesPath() (string, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	if configDir == "" {
		return "", fmt.Errorf("user config directory unavailable")
	}
	return filepath.Join(configDir, "rigwatch", "themes.json"), nil
}

func (p ThemePreferences) ThemeNameForHost(hostName string) string {
	if p.Hosts == nil {
		return defaultThemeName
	}
	if name := p.Hosts[hostName]; name != "" {
		return ThemeByName(name).Name
	}
	return defaultThemeName
}

func (p *ThemePreferences) SetHostTheme(hostName, themeName string) {
	if p.Hosts == nil {
		p.Hosts = make(map[string]string)
	}
	p.Hosts[hostName] = ThemeByName(themeName).Name
}

// chromeTheme is the palette everything outside a host tile draws in: headers,
// the host picker, settings, help. It follows the configured default theme.
func (m Model) chromeTheme() Theme {
	if m.settings.DefaultTheme != "" {
		return ThemeByName(m.settings.DefaultTheme)
	}
	return builtInThemes[0]
}

func (m Model) themeForHost(hostName string) Theme {
	theme := m.baseThemeForHost(hostName)
	// Calm mode dims a host only while it is healthy; the moment an alert fires
	// it snaps back to full color, which is the whole point.
	if m.settings.CalmMode && m.worstHostSeverity(hostName) == SevOK {
		return calmTheme(theme)
	}
	return theme
}

func (m Model) baseThemeForHost(hostName string) Theme {
	// A host with no explicit per-host theme uses the configured default theme.
	if _, ok := m.themePrefs.Hosts[hostName]; !ok && m.settings.DefaultTheme != "" {
		return ThemeByName(m.settings.DefaultTheme)
	}
	return ThemeByName(m.themePrefs.ThemeNameForHost(hostName))
}

// worstHostSeverity is the highest active alert severity for a host given the
// current settings, or SevOK when there is no telemetry yet.
func (m Model) worstHostSeverity(hostName string) Severity {
	// An unreachable host outranks anything its last (now stale) sample said.
	if _, offline := m.hostOffline(hostName); offline {
		return SevCrit
	}
	worst := worstSeverity(m.sysInfos[hostName], m.settings.Thresholds)
	// A throttled GPU or a disk filling in hours is as much a problem as a
	// threshold crossing, so it recolors the tile and keeps calm mode off.
	for _, in := range m.metricHistories[hostName].Insights {
		if in.Sev > worst {
			worst = in.Sev
		}
	}
	return worst
}

func (m Model) renderHostThemed(hostName string, render func() string) string {
	return renderWithTheme(m.themeForHost(hostName), render)
}

func (m Model) renderThemedHostPanel(host internal.SSHHost, focused bool, body string, width int) string {
	theme := m.themeForHost(host.Name)
	sev := m.worstHostSeverity(host.Name)
	title := "◈ " + host.Name
	if focused {
		title += " [" + theme.Name + "]"
	}
	return renderWithTheme(theme, func() string {
		return activeStyle.Tile(title, m.hostTileMeta(host.Name), body, width, sev, focused)
	})
}

// hostTileMeta is the status readout in a host tile's frame: how long the host
// has been unreachable, or how long it has been up.
func (m Model) hostTileMeta(hostName string) string {
	if since, offline := m.hostOffline(hostName); offline {
		return dangerStyle.Render("✕ OFFLINE " + formatDowntime(time.Since(since)))
	}
	info := m.sysInfos[hostName]
	if info == nil {
		return ""
	}
	meta := successStyle.Render("●") + mutedStyle.Render(" live")
	if info.Uptime > 0 {
		meta += mutedStyle.Render(" · up " + formatUptime(info.Uptime))
	}
	return meta
}

// plainTile builds a Tile that draws a host as one of the style's own panels.
// An active alert recolors the whole tile (border + title) so a problem host
// stands out at a glance. Severity outranks focus highlighting; a healthy
// focused tile keeps the focus color.
func plainTile(panel func(title, body string, width int, sev Severity) string) func(title, meta, body string, width int, sev Severity, focused bool) string {
	return func(title, _, body string, width int, sev Severity, focused bool) string {
		title = severityMarker(sev) + title
		accent := cyanColor
		hasAccent := focused
		switch sev {
		case SevCrit:
			accent, hasAccent = dangerColor, true
		case SevWarn:
			accent, hasAccent = warningColor, true
		}
		if !hasAccent {
			return panel(title, body, width, SevOK)
		}
		originalBorder := panelBorderStyle
		originalTitle := panelTitleStyle
		panelBorderStyle = lipgloss.NewStyle().Foreground(accent).Bold(true)
		panelTitleStyle = lipgloss.NewStyle().Foreground(accent).Bold(true)
		defer func() {
			panelBorderStyle = originalBorder
			panelTitleStyle = originalTitle
		}()
		return panel(title, body, width, SevOK)
	}
}

func renderWithTheme(theme Theme, render func() string) string {
	snapshot := captureThemeState()
	applyTheme(theme)
	defer restoreThemeState(snapshot)
	return render()
}

type themeState struct {
	inkColor, mutedColor, violetColor, magentaColor, cyanColor lipgloss.Color
	successColor, warningColor, dangerColor                    lipgloss.Color
	panelBgColor, panelDimColor                                lipgloss.Color
	coolRamp, heatRamp, spectrumRamp                           []colorStop
	titleStyle, headerStyle, mutedStyle                        lipgloss.Style
	successStyle, warningStyle, dangerStyle                    lipgloss.Style
	accentStyle, emptyBarStyle, panelBorderStyle               lipgloss.Style
	panelTitleStyle, panelTextStyle, panelShellStyle           lipgloss.Style
}

func captureThemeState() themeState {
	return themeState{
		inkColor: inkColor, mutedColor: mutedColor, violetColor: violetColor, magentaColor: magentaColor, cyanColor: cyanColor,
		successColor: successColor, warningColor: warningColor, dangerColor: dangerColor,
		panelBgColor: panelBgColor, panelDimColor: panelDimColor,
		coolRamp: coolRamp, heatRamp: heatRamp, spectrumRamp: spectrumRamp,
		titleStyle: titleStyle, headerStyle: headerStyle, mutedStyle: mutedStyle,
		successStyle: successStyle, warningStyle: warningStyle, dangerStyle: dangerStyle,
		accentStyle: accentStyle, emptyBarStyle: emptyBarStyle, panelBorderStyle: panelBorderStyle,
		panelTitleStyle: panelTitleStyle, panelTextStyle: panelTextStyle, panelShellStyle: panelShellStyle,
	}
}

func restoreThemeState(state themeState) {
	inkColor, mutedColor, violetColor, magentaColor, cyanColor = state.inkColor, state.mutedColor, state.violetColor, state.magentaColor, state.cyanColor
	successColor, warningColor, dangerColor = state.successColor, state.warningColor, state.dangerColor
	panelBgColor, panelDimColor = state.panelBgColor, state.panelDimColor
	coolRamp, heatRamp, spectrumRamp = state.coolRamp, state.heatRamp, state.spectrumRamp
	titleStyle, headerStyle, mutedStyle = state.titleStyle, state.headerStyle, state.mutedStyle
	successStyle, warningStyle, dangerStyle = state.successStyle, state.warningStyle, state.dangerStyle
	accentStyle, emptyBarStyle, panelBorderStyle = state.accentStyle, state.emptyBarStyle, state.panelBorderStyle
	panelTitleStyle, panelTextStyle, panelShellStyle = state.panelTitleStyle, state.panelTextStyle, state.panelShellStyle
}

func applyTheme(theme Theme) {
	inkColor = theme.Ink
	mutedColor = theme.Muted
	violetColor = theme.Border
	magentaColor = theme.Title
	cyanColor = theme.Accent
	successColor = theme.Success
	warningColor = theme.Warning
	dangerColor = theme.Danger
	panelBgColor = theme.PanelBg
	panelDimColor = theme.PanelDim
	// Ramps are never mutated in place, so the theme's own slices are shared
	// rather than copied on every theme switch (several per host per frame).
	coolRamp = theme.CoolRamp
	heatRamp = theme.HeatRamp
	spectrumRamp = theme.Spectrum

	titleStyle = lipgloss.NewStyle().Bold(true).Foreground(theme.Accent).Background(theme.TitleBg).Padding(0, 1)
	headerStyle = lipgloss.NewStyle().Bold(true).Foreground(theme.Border)
	mutedStyle = lipgloss.NewStyle().Foreground(theme.Muted)
	successStyle = lipgloss.NewStyle().Foreground(theme.Success).Bold(true)
	warningStyle = lipgloss.NewStyle().Foreground(theme.Warning).Bold(true)
	dangerStyle = lipgloss.NewStyle().Foreground(theme.Danger).Bold(true)
	accentStyle = lipgloss.NewStyle().Foreground(theme.Accent).Bold(true)
	emptyBarStyle = lipgloss.NewStyle().Foreground(theme.PanelDim)
	panelBorderStyle = lipgloss.NewStyle().Foreground(theme.Border)
	panelTitleStyle = lipgloss.NewStyle().Foreground(theme.Title).Bold(true)
	panelTextStyle = lipgloss.NewStyle().Foreground(theme.Ink)
	panelShellStyle = lipgloss.NewStyle().Foreground(theme.Ink).Background(theme.PanelBg)
}

func cloneRamp(ramp []colorStop) []colorStop {
	out := make([]colorStop, len(ramp))
	copy(out, ramp)
	return out
}

func hexRed(hex string) float64 {
	return float64(parseHexByte(hex, 1))
}

func hexGreen(hex string) float64 {
	return float64(parseHexByte(hex, 3))
}

func hexBlue(hex string) float64 {
	return float64(parseHexByte(hex, 5))
}

func parseHexByte(hex string, start int) uint8 {
	if len(hex) < start+2 {
		return 0
	}
	value, err := strconv.ParseUint(hex[start:start+2], 16, 8)
	if err != nil {
		return 0
	}
	return uint8(value)
}

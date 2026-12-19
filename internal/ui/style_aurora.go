package ui

import (
	"hash/fnv"
	"math"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// aurora is the showpiece look. Frames are drawn in the palette's spectrum, each
// panel in its own band of it; titles are solid pills with a live readout at the
// other end of the bar; gauges are heat-graded with the warn and crit levels
// notched into the track; history is a braille area graph whose color climbs
// with the reading; and the header carries keycaps over a moving wave.
//
// Only the header wave and critical frames animate. A healthy panel is static,
// so an idle dashboard repaints three header lines per tick and nothing else.

func auroraStyle() Style {
	return Style{
		Name:    styleAurora,
		Blurb:   "gradient frames, dials, area graphs",
		Palette: defaultThemeName,
		Panel:   auroraPanel,
		Tile:    auroraTile,
		Hero:    auroraHero,
		Bar:     auroraBar,
		Trend:   auroraTrend,
		Rich:    true,
	}
}

type frameGlyphs struct{ tl, tr, bl, br, h, v string }

var (
	auroraPanelGlyphs = frameGlyphs{"╭", "╮", "╰", "╯", "─", "│"}
	auroraTileGlyphs  = frameGlyphs{"┏", "┓", "┗", "┛", "━", "┃"}
)

// auroraBandWidth is how much of the spectrum one panel's frame sweeps through.
const auroraBandWidth = 0.34

// auroraBand picks the slice of the spectrum a panel is drawn in. Related panels
// share a band, so the eye learns "green is CPU, violet is GPU" the way it does
// with btop's boxes; anything unrecognized gets a stable band from its name.
func auroraBand(title string) (lo, hi float64) {
	for _, band := range []struct {
		prefix string
		lo     float64
	}{
		{"CPU", 0.00}, {"LOAD", 0.06}, {"TOP", 0.12},
		{"RAM", 0.20}, {"SWAP", 0.26},
		{"NETWORK", 0.34}, {"DISK I/O", 0.40}, {"DISK", 0.30},
		{"GPU", 0.52},
		{"TEMP", 0.66}, {"FANS", 0.60},
	} {
		if strings.HasPrefix(title, band.prefix) {
			return band.lo, band.lo + auroraBandWidth
		}
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(title))
	lo = float64(h.Sum32()%12) / 12 * (1 - auroraBandWidth)
	return lo, lo + auroraBandWidth
}

type auroraFrame struct {
	glyphs frameGlyphs
	title  string
	meta   string
	body   string
	width  int
	sev    Severity
	lo, hi float64 // band of the spectrum the frame sweeps through
	bold   bool
	lit    bool // focused: drawn in the focus color instead of the spectrum
}

// draw renders the frame: width columns wide, body+2 lines tall. The gradient
// runs diagonally, so the frame reads as one lit object rather than four sides.
func (f auroraFrame) draw() string {
	width := max(16, f.width)
	inner := width - 2
	lines := strings.Split(strings.TrimRight(f.body, "\n"), "\n")
	height := len(lines) + 2
	span := float64(width + 2*height)

	ramp, lo, hi := spectrumRamp, f.lo, f.hi
	switch {
	case f.sev == SevWarn:
		warn := toRGB(warningColor)
		ramp, lo, hi = rampFromColors(warn.color(), mixRGB(warn, toRGB(dangerColor), 0.45).color()), 0, 1
	case f.sev == SevCrit:
		crit := toRGB(pulseColor(dangerColor, activeFrame))
		ramp, lo, hi = rampFromColors(crit.color(), mixRGB(crit, toRGB(magentaColor), 0.45).color()), 0, 1
	case f.lit:
		focus := toRGB(cyanColor)
		ramp, lo, hi = rampFromColors(focus.color(), mixRGB(focus, rgbWhite, 0.55).color()), 0, 1
	}
	at := func(x, y int) rgb { return rampRGB(lo+(hi-lo)*float64(x+2*y)/span, ramp) }
	paint := paintFG
	if f.bold {
		paint = paintBold
	}

	var b strings.Builder
	b.Grow(height * (inner + 64))

	// Top edge: corner, a title pill, the rule, the meta readout, corner.
	titleText := severityMarker(f.sev) + f.title
	if maxTitle := width - 8; lipgloss.Width(titleText) > maxTitle {
		titleText = truncateVisible(titleText, maxTitle)
	}
	pillColor := at(2, 0)
	pillWidth := lipgloss.Width(titleText) + 4
	metaWidth := 0
	if f.meta != "" {
		if w := lipgloss.Width(f.meta) + 2; pillWidth+w+5 <= width {
			metaWidth = w
		}
	}

	x := 0
	edge := func(glyph string, y int) {
		b.WriteString(paint(at(x, y), glyph))
		x++
	}
	edge(f.glyphs.tl, 0)
	edge(f.glyphs.h, 0)
	b.WriteString(paintFG(pillColor, "▐"))
	b.WriteString(paintChip(toRGB(panelBgColor), pillColor, " "+titleText+" "))
	b.WriteString(paintFG(pillColor, "▌"))
	x += pillWidth
	ruleEnd := width - 1
	if metaWidth > 0 {
		ruleEnd -= metaWidth + 1
	}
	for x < ruleEnd {
		edge(f.glyphs.h, 0)
	}
	if metaWidth > 0 {
		b.WriteString(" " + f.meta + " ")
		x += metaWidth
		edge(f.glyphs.h, 0)
	}
	edge(f.glyphs.tr, 0)

	fill := panelFillSGR()
	for i, line := range lines {
		y := i + 1
		visible := lipgloss.Width(line)
		if visible > inner {
			line = ansi.Truncate(line, inner, "")
			visible = lipgloss.Width(line)
		}
		b.WriteString("\n")
		b.WriteString(paint(at(0, y), f.glyphs.v))
		b.WriteString(applyPanelFill(line+strings.Repeat(" ", inner-visible), fill))
		b.WriteString(paint(at(width-1, y), f.glyphs.v))
	}

	b.WriteString("\n")
	x = 0
	edge(f.glyphs.bl, height-1)
	for x < width-1 {
		edge(f.glyphs.h, height-1)
	}
	edge(f.glyphs.br, height-1)
	return b.String()
}

func auroraPanel(title, meta, body string, width int, sev Severity) string {
	lo, hi := auroraBand(title)
	return auroraFrame{glyphs: auroraPanelGlyphs, title: title, meta: meta, body: body, width: width, sev: sev, lo: lo, hi: hi}.draw()
}

// auroraTile frames one host in a heavy border that runs the whole spectrum, so
// a host reads as a single object and its panels as parts of it.
func auroraTile(title, meta, body string, width int, sev Severity, focused bool) string {
	return auroraFrame{glyphs: auroraTileGlyphs, title: title, meta: meta, body: body, width: width, sev: sev, lo: 0, hi: 1, bold: true, lit: focused}.draw()
}

// auroraHero is a three-line header: an identity ribbon with the status readouts
// right-aligned, a row of keycaps, and a wave that drifts through the spectrum.
func auroraHero(title string, info heroInfo, width, frame int) string {
	width = max(40, width)
	ink, muted, accent := toRGB(inkColor), toRGB(mutedColor), toRGB(cyanColor)
	dark := toRGB(panelBgColor)

	head, crumb, _ := strings.Cut(title, " // ")

	// The wordmark pill is lit by the spectrum, one cell at a time.
	var left strings.Builder
	label := []rune(" " + head + " ")
	pillAt := func(i int) rgb { return rampRGB(0.85*float64(i)/float64(len(label)+1), spectrumRamp) }
	left.WriteString(paintFG(pillAt(0), "▐"))
	for i, r := range label {
		left.WriteString(paintChip(dark, pillAt(i+1), string(r)))
	}
	left.WriteString(paintFG(pillAt(len(label)+1), "▌"))
	if crumb != "" {
		left.WriteString(" " + paintFG(muted, "›") + " " + paintBold(ink, crumb))
	}
	if activeToast != "" {
		left.WriteString("  " + paintBold(accent, "✦ "+activeToast))
	}
	if info.Status != "" {
		left.WriteString("  " + paintBold(accent, info.Status))
	}
	if activeNotice != "" {
		left.WriteString("  " + paintBold(toRGB(warningColor), activeNotice))
	}
	line1 := left.String()
	if lipgloss.Width(line1) > width {
		line1 = ansi.Truncate(line1, width, "…")
	}

	// Readouts fill whatever the ribbon left over; the oldest-news ones (the
	// version) are the first to go on a narrow terminal.
	stats := make([]string, len(info.Stats))
	for i, stat := range info.Stats {
		if name, value, ok := strings.Cut(stat, " "); ok {
			stats[i] = paintFG(muted, name) + " " + paintFG(ink, value)
		} else {
			stats[i] = paintFG(muted, stat)
		}
	}
	sep := paintFG(toRGB(panelDimColor), "  ·  ")
	for len(stats) > 0 {
		right := strings.Join(stats, sep)
		if gap := width - lipgloss.Width(line1) - lipgloss.Width(right); gap >= 2 {
			line1 += strings.Repeat(" ", gap) + right
			break
		}
		stats = stats[1:]
	}

	return line1 + "\n" + auroraKeycaps(info.Keys, width) + "\n" + auroraWave(width, frame)
}

// auroraKeycaps renders key hints as keycaps. When they do not all fit, hints
// are dropped from the middle: the first ones are the screen's main actions and
// the last ones (help, quit) are the way out.
func auroraKeycaps(keys []keyHint, width int) string {
	accent, dim, muted, dark := toRGB(cyanColor), toRGB(panelDimColor), toRGB(mutedColor), toRGB(panelBgColor)
	render := func(k keyHint) string {
		if k.Focused {
			return paintChip(dark, accent, " "+k.Key+" "+k.Label+" ")
		}
		return paintChip(accent, dim, " "+k.Key+" ") + " " + paintFG(muted, k.Label)
	}
	hintWidth := func(k keyHint) int {
		return lipgloss.Width(k.Key) + lipgloss.Width(k.Label) + 3
	}

	keys = append([]keyHint(nil), keys...)
	total := func() int {
		w := 0
		for i, k := range keys {
			if i > 0 {
				w += 2
			}
			w += hintWidth(k)
		}
		return w
	}
	for total() > width && len(keys) > 2 {
		drop := len(keys) - 3
		keys = append(keys[:drop], keys[drop+1:]...)
	}

	parts := make([]string, len(keys))
	for i, k := range keys {
		parts[i] = render(k)
	}
	line := strings.Join(parts, "  ")
	if lipgloss.Width(line) > width {
		line = ansi.Truncate(line, width, "")
	}
	return line
}

var blockLevels = [9]string{" ", "▁", "▂", "▃", "▄", "▅", "▆", "▇", "█"}

// auroraWave is the header's moving skyline: three sines of different pitch
// summed into a waveform, colored by a slowly drifting slice of the spectrum and
// fading toward the background where the wave is low. Its height follows
// activeLoad, so the wave is a ripple over an idle fleet and a swell over a
// busy one.
func auroraWave(width, frame int) string {
	bg := toRGB(panelBgColor)
	t := float64(frame)
	drift := 0.5 + 0.5*math.Sin(t*0.03)
	energy := 0.22 + 0.78*clamp01(activeLoad)

	var b strings.Builder
	b.Grow(width * 24)
	for x := range width {
		fx := float64(x)
		h := 0.5 +
			0.26*math.Sin(fx*0.19+t*0.33) +
			0.16*math.Sin(fx*0.071-t*0.21) +
			0.08*math.Sin(fx*0.43+t*0.57)
		h = clamp01(h) * energy
		level := clampInt(int(math.Round(h*8)), 1, 8)
		pos := float64(x)/float64(max(1, width-1))*0.75 + drift*0.25
		color := mixRGB(bg, rampRGB(pos, spectrumRamp), 0.30+0.70*h)
		b.WriteString(paintFG(color, blockLevels[level]))
	}
	return b.String()
}

// auroraBar is a heat-graded gauge. The fill sweeps from the ramp's cool end to
// the color of the current reading, its leading cell is lit brighter, and the
// warn and crit levels are notched into the empty track in their own colors, so
// the distance to trouble is readable without a number.
func auroraBar(percent float64, width int, t Threshold, full, _ string) string {
	width = clampInt(width, 1, 120)
	percent = math.Max(0, math.Min(100, percent))
	filled := clampInt(int(math.Round(float64(width)*percent/100.0)), 0, width)
	if filled == 0 && percent > 0 {
		filled = 1 // a non-zero reading always shows
	}
	tip := heatRampPos(percent, t)

	// Thick gauges leave a hairline above the bar so stacked ones stay distinct;
	// the callers' thin and half-height glyphs keep their weight.
	glyph := "▆"
	switch full {
	case "━", "▄":
		glyph = full
	}

	track := toRGB(panelDimColor)
	notch := func(level float64) int {
		if level <= 0 || level >= 100 {
			return -1
		}
		return clampInt(int(float64(width)*level/100.0), 0, width-1)
	}
	warnCell, critCell := notch(t.Warn), notch(t.Crit)

	var b strings.Builder
	b.Grow(width * 24)
	for i := range width {
		if i < filled {
			frac := 1.0
			if filled > 1 {
				frac = float64(i) / float64(filled-1)
			}
			c := rampRGB(tip*frac, heatRamp)
			if i == filled-1 {
				c = mixRGB(c, rgbWhite, 0.38)
			}
			b.WriteString(paintFG(c, glyph))
			continue
		}
		c := track
		switch i {
		case critCell:
			c = mixRGB(track, toRGB(dangerColor), 0.62)
		case warnCell:
			c = mixRGB(track, toRGB(warningColor), 0.55)
		}
		b.WriteString(paintFG(c, glyph))
	}
	return b.String()
}

// auroraTrend is a braille area graph colored by height: every cell takes the
// color of the level it sits at, so a spike is green at its foot and red at its
// tip, and the graph doubles as its own scale. Thresholded metrics climb the
// heat ramp (amber at warn, red at crit); the rest climb the palette's cool one.
func auroraTrend(values []float64, width, rows int, t Threshold) string {
	width = clampInt(width, 1, 160)
	rows = clampInt(rows, 1, 8)
	floor := paintFG(toRGB(panelDimColor), strings.Repeat(brailleBaseline, width))
	if len(values) == 0 {
		return strings.Repeat(strings.Repeat(" ", width)+"\n", rows-1) + floor
	}

	samples := resampleValues(values, width*2)
	thresholded := t.Warn > 0 || t.Crit > 0
	colorAt := func(level float64) rgb {
		if thresholded {
			return rampRGB(heatRampPos(level, t), heatRamp)
		}
		return rampRGB(0.12+0.88*clamp01(level/100), coolRamp)
	}
	dim := toRGB(panelDimColor)

	lines := make([]string, rows)
	for row := range rows {
		var b strings.Builder
		b.Grow(width * 24)
		// The band of readings this text row covers.
		bandTop := 100 * float64(rows-row) / float64(rows)
		for i := range width {
			left, right := samples[i*2], samples[i*2+1]
			glyph := brailleCell(left, right, row, rows)
			if glyph == "\u2800" {
				if row == rows-1 {
					b.WriteString(paintFG(dim, brailleBaseline)) // idle: keep the axis
				} else {
					b.WriteByte(' ')
				}
				continue
			}
			b.WriteString(paintFG(colorAt(math.Min(math.Max(left, right), bandTop)), glyph))
		}
		lines[row] = b.String()
	}
	return strings.Join(lines, "\n")
}

package ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/allisonhere/rigwatch/internal"
	"github.com/charmbracelet/lipgloss"
)

// The rich widget set: what the metric panels draw under a Style with Rich set.
// Everything here renders through the active style's Bar and Trend, and reads
// the active theme, so it follows palette and calm mode like the rest.

// activeLoad is the fleet's mean CPU load (0..1) this frame, published by
// View(). The header wave rides it: ripples on an idle fleet, swell on a busy
// one, so the header shows at a glance how hard the machines are working.
var activeLoad = 0.5

// activeGraphRows is how tall the single-host view's area graphs are this
// frame. View() sizes it to the terminal, so a tall window spends its spare rows
// on graph resolution instead of on blank space under the panels; 0 means the
// default.
var activeGraphRows int

// graphRowsFor is the area-graph height for a terminal of the given height.
func graphRowsFor(height int) int {
	return clampInt((height-26)/6, 2, 6)
}

// graphRows is how many text rows a history graph gets. The single-host view has
// room for a proper area graph; grid tiles stay at one row so the panel stack
// still fits.
func graphRows(extended bool) int {
	if !activeStyle.Rich {
		return trendRows(extended)
	}
	if !extended {
		return 1
	}
	if activeGraphRows > 0 {
		return activeGraphRows
	}
	return 3
}

// richValue renders a reading in its severity color, bold.
func richValue(text string, sev Severity) string {
	return severityStyle(sev, panelTextStyle.Bold(true)).Render(text)
}

// richGauge is one labeled gauge row: " LABEL ▆▆▆▆▆▆▆▆  value". valueWidth is
// the width reserved for the value so stacked rows line their bars up.
func richGauge(label string, percent float64, t Threshold, value string, valueWidth, width int) string {
	const labelWidth = 5
	barWidth := max(4, width-1-labelWidth-1-2-valueWidth)
	return " " + accentStyle.Render(fmt.Sprintf("%-*s", labelWidth, label)) + " " +
		renderNeonProgressBarSev(percent, barWidth, t) + "  " + padVisible(value, valueWidth)
}

// richHero is the lead row of a single-metric panel: the reading large and
// bold, its gauge, then a detail string.
func richHero(reading string, sev Severity, percent float64, t Threshold, detail string, width int) string {
	const readingWidth = 6 // "100.0%"
	detailWidth := lipgloss.Width(detail)
	if detailWidth > 0 {
		detailWidth += 2
	}
	barWidth := max(4, width-1-readingWidth-2-detailWidth-1)
	row := " " + richValue(fmt.Sprintf("%*s", readingWidth, reading), sev) + "  " +
		renderNeonProgressBarSev(percent, barWidth, t)
	if detail != "" {
		row += "  " + mutedStyle.Render(detail)
	}
	return row
}

// indentBlock prefixes every line of s with one space.
func indentBlock(s string) string {
	return " " + strings.ReplaceAll(s, "\n", "\n ")
}

// renderCoreEqualizer draws every core as a two-row bar, sixteen levels tall and
// heat-colored. It packs as many cores per row as fit, widening the bars when
// there are few cores and dropping the gaps when there are many.
func renderCoreEqualizer(cores []internal.CPUCoreInfo, width int) string {
	if len(cores) == 0 || width < 4 {
		return ""
	}
	// Widest format that shows every core on one row; otherwise pack and wrap.
	barWidth, gap := 1, 0
	for _, format := range [][2]int{{3, 1}, {2, 1}, {1, 1}} {
		if len(cores)*(format[0]+format[1])-format[1] <= width {
			barWidth, gap = format[0], format[1]
			break
		}
	}
	perRow := max(1, (width+gap)/(barWidth+gap))
	dim := toRGB(panelDimColor)

	var rows []string
	for start := 0; start < len(cores); start += perRow {
		end := min(len(cores), start+perRow)
		var top, bottom strings.Builder
		for i, core := range cores[start:end] {
			if i > 0 && gap > 0 {
				top.WriteString(strings.Repeat(" ", gap))
				bottom.WriteString(strings.Repeat(" ", gap))
			}
			pct := math.Max(0, math.Min(100, core.UsagePercent))
			// Clamped as an int too: a NaN reading survives the float clamp and
			// converts to a wild index.
			level := clampInt(int(math.Round(pct/100*16)), 0, 16)
			if level == 0 && pct > 0 {
				level = 1
			}
			color := rampRGB(heatRampPos(pct, activeThresholds.CPUPct), heatRamp)
			if level == 0 {
				top.WriteString(strings.Repeat(" ", barWidth))
				bottom.WriteString(paintFG(dim, strings.Repeat("▁", barWidth)))
				continue
			}
			top.WriteString(paintFG(mixRGB(color, rgbWhite, 0.2), strings.Repeat(blockLevels[max(0, level-8)], barWidth)))
			bottom.WriteString(paintFG(color, strings.Repeat(blockLevels[min(8, level)], barWidth)))
		}
		rows = append(rows, top.String(), bottom.String())
	}
	return strings.Join(rows, "\n")
}

// richOverviewBody is an overview card's vitals: one gauge per subsystem, with
// the reading spelled out beside it.
func richOverviewBody(info *internal.SystemInfo, width int) string {
	th := activeThresholds
	type gauge struct {
		label   string
		percent float64
		t       Threshold
		value   string
	}
	gauges := []gauge{{"CPU", info.CPU.UsagePercent, th.CPUPct,
		richValue(fmt.Sprintf("%.0f%%", info.CPU.UsagePercent), severityFor(info.CPU.UsagePercent, th.CPUPct))}}
	if info.RAM.Total > 0 {
		gauges = append(gauges, gauge{"RAM", info.RAM.UsagePercent, th.RAMPct,
			richValue(fmt.Sprintf("%.0f%%", info.RAM.UsagePercent), severityFor(info.RAM.UsagePercent, th.RAMPct)) +
				mutedStyle.Render(fmt.Sprintf(" of %.0f GB", float64(info.RAM.Total)/1024))})
	}
	fullest, mount := -1.0, ""
	for _, d := range info.Disk {
		if pct, ok := parsePercent(d.UsagePercent); ok && pct > fullest {
			fullest, mount = pct, d.MountPoint
		}
	}
	if fullest >= 0 {
		gauges = append(gauges, gauge{"DISK", fullest, th.DiskPct,
			richValue(fmt.Sprintf("%.0f%%", fullest), severityFor(fullest, th.DiskPct)) +
				mutedStyle.Render(" "+truncateVisible(mount, 12))})
	}
	if len(info.GPUs) > 0 {
		tot := totalGPUs(info.GPUs)
		value := richValue(fmt.Sprintf("%.0f%%", tot.util), severityFor(tot.util, th.GPUPct))
		if tot.maxTemp > 0 {
			value += " " + severityStyle(severityFor(float64(tot.maxTemp), th.GPUTempC), mutedStyle).Render(fmt.Sprintf("%d°C", tot.maxTemp))
		}
		gauges = append(gauges, gauge{"GPU", tot.util, th.GPUPct, value})
		if tot.vramTotal > 0 {
			gauges = append(gauges, gauge{"VRAM", tot.vramPct, Threshold{},
				panelTextStyle.Render(fmt.Sprintf("%.0f%%", tot.vramPct)) +
					mutedStyle.Render(fmt.Sprintf(" of %.0f GB", float64(tot.vramTotal)/1024))})
		}
	}

	valueWidth := 0
	for _, g := range gauges {
		valueWidth = max(valueWidth, lipgloss.Width(g.value))
	}
	rows := make([]string, len(gauges))
	for i, g := range gauges {
		rows[i] = richGauge(g.label, g.percent, g.t, g.value, valueWidth, width-2)
	}
	return strings.Join(rows, "\n")
}

// -- dials --

const (
	dialCols = 11
	dialRows = 4
)

type dialDot struct {
	bit  rune
	frac float64 // position along the arc, 0 at its start and 1 at its end
}

// dialMask is the arc of a dial as braille dots: a 250° sweep, two dots thick,
// rasterized once onto a dialCols x dialRows cell canvas. Braille dots are
// square (a cell is 2x4 dots and twice as tall as wide), so a circle in dot
// space is a circle on screen.
var dialMask = buildDialMask()

func buildDialMask() (mask [dialRows][dialCols][]dialDot) {
	const (
		cx, cy         = 10.5, 9.5
		rInner, rOuter = 8.3, 10.2
		startDeg       = 215.0
		sweepDeg       = 250.0
	)
	bits := [2][4]rune{{0x01, 0x02, 0x04, 0x40}, {0x08, 0x10, 0x20, 0x80}}
	for py := range dialRows * 4 {
		for px := range dialCols * 2 {
			dx, dy := float64(px)-cx, cy-float64(py)
			if r := math.Hypot(dx, dy); r < rInner || r > rOuter {
				continue
			}
			deg := math.Atan2(dy, dx) * 180 / math.Pi
			if deg < -90 {
				deg += 360
			}
			frac := (startDeg - deg) / sweepDeg
			if frac < 0 || frac > 1 {
				continue
			}
			cell := &mask[py/4][px/2]
			*cell = append(*cell, dialDot{bit: bits[px%2][py%4], frac: frac})
		}
	}
	return mask
}

// dial is one arc gauge.
type dial struct {
	label   string
	value   string
	percent float64
	t       Threshold
}

// render draws the dial: the arc is a heat scale lit up to the reading, with the
// value and label set inside it.
func (d dial) render() [dialRows]string {
	frac := clamp01(d.percent / 100)
	track := mixRGB(toRGB(panelDimColor), toRGB(mutedColor), 0.25)

	var cells [dialRows][dialCols]string
	for row := range dialRows {
		for col := range dialCols {
			var lit, unlit rune
			reach := 0.0
			for _, dot := range dialMask[row][col] {
				if dot.frac <= frac && frac > 0 {
					lit |= dot.bit
					reach = math.Max(reach, dot.frac)
				} else {
					unlit |= dot.bit
				}
			}
			switch {
			case lit != 0:
				// A cell holds one color, so the cell the reading ends in shows
				// only its lit dots; the gap that leaves is the needle.
				cells[row][col] = paintFG(rampRGB(heatRampPos(reach*100, d.t), heatRamp), string(0x2800|lit))
			case unlit != 0:
				cells[row][col] = paintFG(track, string(0x2800|unlit))
			default:
				cells[row][col] = " "
			}
		}
	}

	// The arc leaves columns 2-8 free on the value row and 3-7 on the label row.
	overlay := func(row, from, to int, text string) {
		field := to - from
		if lipgloss.Width(text) > field {
			return
		}
		cells[row][from] = centerVisible(text, field)
		for col := from + 1; col < to; col++ {
			cells[row][col] = ""
		}
	}
	overlay(2, 2, 9, richValue(d.value, severityFor(d.percent, d.t)))
	overlay(3, 3, 8, mutedStyle.Render(d.label))

	var out [dialRows]string
	for row := range dialRows {
		out[row] = strings.Join(cells[row][:], "")
	}
	return out
}

// hostDials picks the readings worth a dial, most important first.
func hostDials(info *internal.SystemInfo) []dial {
	th := activeThresholds
	dials := []dial{{"CPU", fmt.Sprintf("%.0f%%", info.CPU.UsagePercent), info.CPU.UsagePercent, th.CPUPct}}

	if len(info.GPUs) > 0 {
		var util, vramUsed, vramTotal int
		for _, g := range info.GPUs {
			util += g.Utilization
			vramUsed += g.VRAMUsed
			vramTotal += g.VRAMTotal
		}
		avg := float64(util) / float64(len(info.GPUs))
		dials = append(dials, dial{"GPU", fmt.Sprintf("%.0f%%", avg), avg, th.GPUPct})
		if vramTotal > 0 {
			pct := float64(vramUsed) / float64(vramTotal) * 100
			dials = append(dials, dial{"VRAM", fmt.Sprintf("%.0f%%", pct), pct, Threshold{}})
		}
	}
	if info.RAM.Total > 0 {
		dials = append(dials, dial{"RAM", fmt.Sprintf("%.0f%%", info.RAM.UsagePercent), info.RAM.UsagePercent, th.RAMPct})
	}

	// Hottest sensor, judged against whichever threshold pair it answers to.
	hottest, hotThreshold := 0.0, th.TempC
	for _, temp := range info.Temps {
		if temp.Celsius > hottest {
			hottest, hotThreshold = temp.Celsius, th.TempC
		}
	}
	for _, g := range info.GPUs {
		if float64(g.Temperature) > hottest {
			hottest, hotThreshold = float64(g.Temperature), th.GPUTempC
		}
	}
	if hottest > 0 {
		dials = append(dials, dial{"TEMP", fmt.Sprintf("%.0f°C", hottest), hottest, hotThreshold})
	}

	fullest := -1.0
	for _, d := range info.Disk {
		if pct, ok := parsePercent(d.UsagePercent); ok && pct > fullest {
			fullest = pct
		}
	}
	if fullest >= 0 {
		dials = append(dials, dial{"DISK", fmt.Sprintf("%.0f%%", fullest), fullest, th.DiskPct})
	}
	if info.Swap.Total > 0 {
		dials = append(dials, dial{"SWAP", fmt.Sprintf("%.0f%%", info.Swap.UsagePercent), info.Swap.UsagePercent, th.SwapPct})
	}
	return dials
}

// renderDialStrip lays the host's dials out evenly across width, dropping the
// least important ones when they do not all fit. Returns "" when not even one
// does.
func renderDialStrip(info *internal.SystemInfo, width int) string {
	dials := hostDials(info)
	const minGap = 2
	if fit := (width + minGap) / (dialCols + minGap); len(dials) > fit {
		dials = dials[:max(0, fit)]
	}
	if len(dials) == 0 {
		return ""
	}
	gap := min(10, (width-len(dials)*dialCols)/(len(dials)+1))
	block := len(dials)*dialCols + (len(dials)-1)*gap
	margin := strings.Repeat(" ", max(0, (width-block)/2))
	spacer := strings.Repeat(" ", gap)

	rows := make([]string, dialRows)
	for i, d := range dials {
		rendered := d.render()
		for row := range dialRows {
			if i == 0 {
				rows[row] = margin
			} else {
				rows[row] += spacer
			}
			rows[row] += rendered[row]
		}
	}
	return strings.Join(rows, "\n")
}

// -- panel bodies --

func richCPUBody(cpu internal.CPUInfo, usagePercent float64, sev Severity, history []float64, width int, extended bool) string {
	inner := width - 2
	detail := ""
	if cpu.FreqMHz > 0 {
		detail = fmt.Sprintf("%.1f GHz", float64(cpu.FreqMHz)/1000)
		if cpu.MaxFreqMHz > 0 {
			detail = fmt.Sprintf("%.1f/%.1f GHz", float64(cpu.FreqMHz)/1000, float64(cpu.MaxFreqMHz)/1000)
		}
	}
	var b strings.Builder
	b.WriteString(richHero(fmt.Sprintf("%.1f%%", usagePercent), sev, usagePercent, activeThresholds.CPUPct, detail, inner))
	if len(history) > 1 {
		b.WriteString("\n")
		b.WriteString(indentBlock(renderSparklineRows(history, inner-2, graphRows(extended), activeThresholds.CPUPct)))
	}
	if eq := renderCoreEqualizer(cpu.Cores, inner-2); eq != "" {
		b.WriteString("\n")
		b.WriteString(indentBlock(eq))
	}
	return b.String()
}

func cpuMeta(cpu internal.CPUInfo, width int) string {
	cores := ""
	if cpu.Count != "" {
		cores = cpu.Count + "c"
	}
	model := ""
	if cpu.Model != "" {
		// The title pill and frame take ~18 columns; the model gets the rest.
		if budget := width - 18 - lipgloss.Width(cores) - 3; budget >= 8 {
			model = abbreviateCPUModel(cpu.Model, budget)
		}
	}
	return joinMeta(model, cores)
}

// joinMeta joins the non-empty parts of a title-bar readout.
func joinMeta(parts ...string) string {
	kept := parts[:0]
	for _, p := range parts {
		if p != "" {
			kept = append(kept, p)
		}
	}
	return mutedStyle.Render(strings.Join(kept, " · "))
}

// gpuTotals is the aggregate a GPU panel leads with.
type gpuTotals struct {
	util, vramPct, powerPct float64
	vramUsed, vramTotal     int
	power, powerLimit       int
	maxTemp                 int
}

func totalGPUs(gpus []internal.GPUInfo) gpuTotals {
	var t gpuTotals
	var util int
	for _, g := range gpus {
		util += g.Utilization
		t.vramUsed += g.VRAMUsed
		t.vramTotal += g.VRAMTotal
		t.power += g.PowerDraw
		t.powerLimit += g.PowerLimit
		t.maxTemp = max(t.maxTemp, g.Temperature)
	}
	if len(gpus) > 0 {
		t.util = float64(util) / float64(len(gpus))
	}
	if t.vramTotal > 0 {
		t.vramPct = float64(t.vramUsed) / float64(t.vramTotal) * 100
	}
	if t.powerLimit > 0 {
		t.powerPct = float64(t.power) / float64(t.powerLimit) * 100
	}
	return t
}

func richGPUBody(gpus []internal.GPUInfo, tot gpuTotals, gpuHistory, vramHistory []float64, width int, extended bool) string {
	inner := width - 2
	type gauge struct {
		label   string
		percent float64
		t       Threshold
		value   string
	}
	gauges := []gauge{{"UTIL", tot.util, activeThresholds.GPUPct,
		richValue(fmt.Sprintf("%.0f%%", tot.util), severityFor(tot.util, activeThresholds.GPUPct))}}
	// Integrated and legacy GPUs report no dedicated VRAM; a permanently empty
	// bar would only read as "0% used".
	if tot.vramTotal > 0 {
		gauges = append(gauges, gauge{"VRAM", tot.vramPct, Threshold{},
			panelTextStyle.Render(fmt.Sprintf("%.1f/%.1f GB", float64(tot.vramUsed)/1024, float64(tot.vramTotal)/1024))})
	}
	if extended && tot.powerLimit > 0 {
		gauges = append(gauges, gauge{"PWR", tot.powerPct, Threshold{},
			panelTextStyle.Render(fmt.Sprintf("%d/%d W", tot.power, tot.powerLimit))})
	}
	valueWidth := 0
	for _, g := range gauges {
		valueWidth = max(valueWidth, lipgloss.Width(g.value))
	}

	rows := make([]string, 0, 12)
	for _, g := range gauges {
		rows = append(rows, richGauge(g.label, g.percent, g.t, g.value, valueWidth, inner))
	}
	if extended {
		if line := renderGPUClockLine(gpus, max(8, inner-34)); line != "" {
			rows = append(rows, " "+line)
		}
		if len(gpus) > 1 {
			rows = append(rows, richGPURows(gpus, inner)...)
		}
	}
	if len(gpuHistory) > 1 {
		rows = append(rows, indentBlock(renderSparklineRows(gpuHistory, inner-2, graphRows(extended), activeThresholds.GPUPct)))
	}
	if extended && len(vramHistory) > 1 && tot.vramTotal > 0 {
		rows = append(rows, " "+renderLabeledTrend("VRAM ", vramHistory, inner-7, 1, Threshold{}))
	}
	return strings.Join(rows, "\n")
}

// richGPURows is the per-card breakdown for a multi-GPU rig: utilization and
// VRAM as mini gauges, then draw and temperature.
func richGPURows(gpus []internal.GPUInfo, inner int) []string {
	const limit = 8
	const fixed = 30 // index, both readings, watts and temperature
	barWidth := clampInt((inner-1-fixed)/2, 3, 24)

	rows := make([]string, 0, limit+2)
	rows = append(rows, " "+mutedStyle.Render(fmt.Sprintf("%-2s %-*s %4s  %-*s %6s %5s %5s",
		"#", barWidth, "UTIL", "", barWidth, "VRAM", "", "PWR", "TEMP")))
	for i, g := range gpus {
		if i == limit {
			rows = append(rows, " "+mutedStyle.Render(fmt.Sprintf("+%d more", len(gpus)-limit)))
			break
		}
		vramPct := 0.0
		if g.VRAMTotal > 0 {
			vramPct = float64(g.VRAMUsed) / float64(g.VRAMTotal) * 100
		}
		util := float64(g.Utilization)
		tempSev := severityFor(float64(g.Temperature), activeThresholds.GPUTempC)
		rows = append(rows, " "+
			accentStyle.Render(fmt.Sprintf("%-2s", truncateVisible(g.Index, 2)))+" "+
			renderThinLineGraphSev(util, barWidth, activeThresholds.GPUPct)+" "+
			richValue(fmt.Sprintf("%3.0f%%", util), severityFor(util, activeThresholds.GPUPct))+"  "+
			renderThinLineGraph(vramPct, barWidth)+" "+
			panelTextStyle.Render(fmt.Sprintf("%5.1fG", float64(g.VRAMUsed)/1024))+" "+
			mutedStyle.Render(fmt.Sprintf("%4dW", g.PowerDraw))+" "+
			severityStyle(tempSev, mutedStyle).Render(fmt.Sprintf("%3d°C", g.Temperature)))
	}
	return rows
}

func gpuMeta(gpus []internal.GPUInfo, tot gpuTotals, width int) string {
	name := fmt.Sprintf("%d GPUs", len(gpus))
	if len(gpus) == 1 {
		name = truncateVisible(gpus[0].Name, clampInt(width-34, 8, 42))
	}
	power := ""
	if tot.power > 0 {
		power = fmt.Sprintf("%dW", tot.power)
	}
	meta := joinMeta(name, power)
	if tot.maxTemp > 0 {
		sev := severityFor(float64(tot.maxTemp), activeThresholds.GPUTempC)
		meta += mutedStyle.Render(" · ") + severityStyle(sev, mutedStyle).Render(fmt.Sprintf("%d°C", tot.maxTemp))
	}
	return meta
}

// invertedBrailleCell is brailleCell hanging from the top edge instead of rising
// from the bottom one, for the lower half of a mirrored graph.
func invertedBrailleCell(left, right float64, row, rows int) string {
	leftBits := [4]rune{0x01, 0x02, 0x04, 0x40}
	rightBits := [4]rune{0x08, 0x10, 0x20, 0x80}
	cell := rune(0x2800)
	// Row 0 is nearest the axis here, so it fills first.
	for i := range brailleColumnDots(brailleLevel(left, rows), rows-1-row, rows) {
		cell |= leftBits[i]
	}
	for i := range brailleColumnDots(brailleLevel(right, rows), rows-1-row, rows) {
		cell |= rightBits[i]
	}
	return string(cell)
}

// renderMirroredGraph draws download rising above a shared axis and upload
// hanging below it. Each direction is scaled to its own peak, as a link's two
// directions routinely differ by orders of magnitude and a shared scale would
// flatten the quieter one to nothing. A rate needs no threshold, so each half
// takes a single color from the palette that deepens toward the axis.
func renderMirroredGraph(rx, tx []float64, width, rowsEach int) string {
	width = clampInt(width, 1, 160)
	scale := func(series []float64) []float64 {
		if len(series) == 0 {
			series = []float64{0}
		}
		peak := 1024.0 // below 1 KB/s the link is idle; do not amplify noise
		for _, v := range series {
			peak = math.Max(peak, v)
		}
		out := make([]float64, len(series))
		for i, v := range series {
			out[i] = v / peak * 100
		}
		return resampleValues(out, width*2)
	}
	down, up := scale(rx), scale(tx)
	downColor, upColor := toRGB(cyanColor), toRGB(magentaColor)
	bg := toRGB(panelBgColor)

	lines := make([]string, 0, rowsEach*2)
	for row := range rowsEach {
		var b strings.Builder
		shade := mixRGB(bg, downColor, 0.55+0.45*float64(rowsEach-row)/float64(rowsEach))
		for i := range width {
			if glyph := brailleCell(down[i*2], down[i*2+1], row, rowsEach); glyph != "\u2800" {
				b.WriteString(paintFG(shade, glyph))
			} else {
				b.WriteByte(' ')
			}
		}
		lines = append(lines, b.String())
	}
	for row := range rowsEach {
		var b strings.Builder
		shade := mixRGB(bg, upColor, 0.55+0.45*float64(row+1)/float64(rowsEach))
		for i := range width {
			if glyph := invertedBrailleCell(up[i*2], up[i*2+1], row, rowsEach); glyph != "\u2800" {
				b.WriteString(paintFG(shade, glyph))
			} else {
				b.WriteByte(' ')
			}
		}
		lines = append(lines, b.String())
	}
	return strings.Join(lines, "\n")
}

func richNetworkBody(network []internal.NetworkInfo, rx, tx []float64, width int, extended bool) string {
	inner := width - 2
	rowsEach := 1
	if extended {
		rowsEach = 2
	}
	graph := strings.Split(renderMirroredGraph(rx, tx, inner-4, rowsEach), "\n")
	down := paintBold(toRGB(cyanColor), "↓")
	up := paintBold(toRGB(magentaColor), "↑")

	rows := make([]string, 0, len(graph)+6)
	for i, line := range graph {
		gutter := " "
		switch i {
		case rowsEach - 1:
			gutter = down
		case rowsEach:
			gutter = up
		}
		rows = append(rows, " "+gutter+" "+line)
	}

	limit := min(len(network), 2)
	if extended {
		limit = min(len(network), 4)
	}
	barWidth := clampInt(inner-40, 4, 32)
	const ceiling = 125.0 * 1024 * 1024 // 125 MB/s ≈ 1 Gbps fills the bar
	for _, iface := range network[:limit] {
		pct := ioRatePercent(float64(iface.RXBps+iface.TXBps), ceiling)
		rows = append(rows, fmt.Sprintf(" %s  %s %s  %s %s %s",
			panelTextStyle.Render(fmt.Sprintf("%-10s", truncateVisible(iface.Name, 10))),
			down, fmt.Sprintf("%-10s", formatBytesPerSecond(iface.RXBps)),
			up, fmt.Sprintf("%-10s", formatBytesPerSecond(iface.TXBps)),
			renderThinLineGraph(pct, barWidth)))
	}
	if len(network) > limit {
		rows = append(rows, " "+mutedStyle.Render(fmt.Sprintf("+%d more interfaces", len(network)-limit)))
	}
	return strings.Join(rows, "\n")
}

func networkMeta(network []internal.NetworkInfo) string {
	var rx, tx uint64
	for _, iface := range network {
		rx += iface.RXBps
		tx += iface.TXBps
	}
	return paintFG(toRGB(cyanColor), "↓ "+formatBytesPerSecond(rx)) + "  " +
		paintFG(toRGB(magentaColor), "↑ "+formatBytesPerSecond(tx))
}

// richLoadBody draws the three load averages as gauges scaled to the core
// count: a full bar is every core busy. Load past that is the queue, so it is
// spelled out in the readout rather than clipped silently.
func richLoadBody(load internal.LoadInfo, cores, width int) string {
	inner := width - 2
	// Saturation is the natural warn line for load; twice that is trouble.
	saturated := Threshold{Warn: 100, Crit: 200}
	rows := make([]string, 0, 3)
	for _, avg := range []struct {
		label string
		value float64
	}{{"1m", load.Load1}, {"5m", load.Load5}, {"15m", load.Load15}} {
		percent := avg.value / float64(cores) * 100
		readout := richValue(fmt.Sprintf("%6.2f", avg.value), severityFor(percent, saturated)) +
			mutedStyle.Render(fmt.Sprintf(" %3.0f%%", percent))
		rows = append(rows, richGauge(avg.label, percent, saturated, readout, 11, inner))
	}
	return strings.Join(rows, "\n")
}

// richProcessRow is a process line with its CPU share drawn as a bar. The bar is
// scaled to the busiest process when that exceeds one core, since CPU% counts
// 100 per core.
func richProcessRow(proc internal.ProcessInfo, busiest float64, width int) string {
	inner := width - 2
	scale := math.Max(100, busiest)
	share := proc.CPUPercent / scale * 100
	cpu := paintBold(rampRGB(heatRampPos(share, Threshold{}), heatRamp), fmt.Sprintf("%5.1f", proc.CPUPercent))
	row := fmt.Sprintf(" %s %s %s %s",
		mutedStyle.Render(fmt.Sprintf("%-7d", proc.PID)),
		panelTextStyle.Render(fmt.Sprintf("%-18s", truncateVisible(proc.Command, 18))),
		cpu,
		panelTextStyle.Render(fmt.Sprintf("%5.1f", proc.MemPercent)))
	if barWidth := min(24, inner-42); barWidth >= 4 {
		row += "  " + renderThinLineGraph(share, barWidth)
	}
	return row
}

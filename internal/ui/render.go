package ui

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/allisonhere/rigwatch/internal"
	"github.com/charmbracelet/lipgloss"
)

func (m Model) renderConnectingProgress() string {
	var b strings.Builder

	totalCount := len(m.selectedHosts)
	connectedCount := 0
	for _, host := range m.selectedHosts {
		if m.clients[host.Name] != nil {
			connectedCount++
		}
	}
	info := heroInfo{
		Stats: []string{
			"v" + internal.ShortVersion(),
			fmt.Sprintf("acquiring %d host signal(s)", totalCount),
			fmt.Sprintf("%d/%d ready", connectedCount, totalCount),
		},
		Keys: []keyHint{{Key: "q", Label: "abort"}},
	}

	b.WriteString(renderHeroHeader("RIGWATCH // CONNECTING", info, m.width, m.animationFrame))
	b.WriteString("\n\n")

	maxNameLen := 0
	for _, host := range m.selectedHosts {
		if len(host.Name) > maxNameLen {
			maxNameLen = len(host.Name)
		}
	}

	cardWidth := clampInt(m.width-4, 36, 82)
	for _, host := range m.selectedHosts {
		client := m.clients[host.Name]
		sysInfo := m.sysInfos[host.Name]

		statusIcon := m.spinner.View()
		statusText := mutedStyle.Render("dialing secure channel")
		if client != nil {
			if sysInfo != nil {
				statusIcon = successStyle.Render("◆")
				statusText = successStyle.Render("telemetry locked")
			} else {
				statusText = warningStyle.Render("sampling machine state")
			}
		}

		paddedName := host.Name + strings.Repeat(" ", maxNameLen-len(host.Name))
		body := fmt.Sprintf("%s  %s  %s\n%s", statusIcon, panelTextStyle.Render(paddedName), statusText, renderSignalBar(cardWidth-4, m.animationFrame+len(host.Name)))
		b.WriteString(renderPanel("HOST LINK", body, cardWidth))
		b.WriteString("\n")
	}

	b.WriteString("\n")
	b.WriteString(mutedStyle.Render("Press q to abort. Signal sweep is cosmetic; metric refresh remains on your configured interval."))
	return clampToHeight(b.String(), m.height)
}

// dashboardKeys is the key row shared by the dashboard screens, after each
// screen's own navigation keys.
func dashboardKeys(nav ...keyHint) []keyHint {
	return append(nav,
		keyHint{Key: "c", Label: "add hosts"},
		keyHint{Key: "v", Label: "modes"},
		keyHint{Key: "e", Label: "timeline"},
		keyHint{Key: "z", Label: "calm"},
		keyHint{Key: "y", Label: "style"},
		keyHint{Key: "?", Label: "help"},
		keyHint{Key: "q", Label: "quit"},
	)
}

// renderSingleHostTile renders one host as a single full-screen quad-style pane,
// so the single-host view matches the grid's tile look (themed border, mirrored
// sections, gradient fill) instead of a bare metrics grid.
func (m Model) renderSingleHostTile(host internal.SSHHost, indicator string) string {
	var b strings.Builder

	hero := heroInfo{Stats: []string{
		"v" + internal.ShortVersion(),
		"refreshed " + m.lastUpdates[host.Name].Format("15:04:05"),
	}}
	if info := m.sysInfos[host.Name]; info != nil && info.Uptime > 0 {
		hero.Stats = append(hero.Stats, "up "+formatUptime(info.Uptime))
	}
	hero.Stats = append(hero.Stats, "interval "+formatInterval(m.updateInterval))
	var nav []keyHint
	if len(m.selectedHosts) > 1 {
		nav = append(nav, keyHint{Key: "n", Label: "next"}, keyHint{Key: "t", Label: "overview"})
	}
	nav = append(nav, keyHint{Key: "g", Label: "grid"}, keyHint{Key: "s", Label: "shell"})
	hero.Keys = dashboardKeys(nav...)

	header := renderHeroHeader("RIGWATCH // "+host.Name+indicator, hero, m.width, m.animationFrame)
	b.WriteString(header)
	b.WriteString("\n\n")

	// Give the pane all the room left below the header (minus its own border).
	bodyLines := max(4, m.height-countRenderedLines(header)-3)
	b.WriteString(m.renderHostPane(host, m.width, bodyLines, false, true))

	out := b.String()
	if m.height > 0 {
		out = clampToHeight(out, m.height)
	}
	return out
}

func (m Model) renderOverview() string {
	var b strings.Builder

	hero := heroInfo{
		Stats: []string{
			"v" + internal.ShortVersion(),
			"refreshed " + time.Now().Format("15:04:05"),
			"interval " + formatInterval(m.updateInterval),
		},
		Keys: dashboardKeys(keyHint{Key: "t", Label: "per-host"}, keyHint{Key: "g", Label: "grid"}),
	}
	b.WriteString(renderHeroHeader(fmt.Sprintf("COMMAND CENTER // %d HOSTS", len(m.selectedHosts)), hero, m.width, m.animationFrame))
	b.WriteString("\n\n")
	b.WriteString(m.renderAlertsSummaryLine())
	b.WriteString("\n")

	layout := paneLayout(m.width, m.height, len(m.selectedHosts), 0, quadPageSize)
	for i := 0; i < len(m.selectedHosts); i += layout.PageSize() {
		cells := make([]string, 0, layout.PageSize())
		for col := 0; col < layout.PageSize() && i+col < len(m.selectedHosts); col++ {
			cells = append(cells, m.renderSingleHostOverview(m.selectedHosts[i+col], layout.CellWidth))
		}
		b.WriteString(joinPaneRows(cells, layout.Columns))
	}

	// More hosts than the terminal has rows for must lose the bottom cards, not
	// the header: the terminal keeps the tail of an over-tall frame.
	return clampToHeight(strings.TrimRight(b.String(), "\n"), m.height)
}

func (m Model) renderSingleHostOverview(host internal.SSHHost, width int) string {
	return m.renderHostThemed(host.Name, func() string {
		return m.renderSingleHostOverviewThemed(host, width)
	})
}

func (m Model) renderSingleHostOverviewThemed(host internal.SSHHost, width int) string {
	// A card is a host tile like any other: its frame carries the host's worst
	// severity, so a wall of cards shows where the trouble is.
	card := func(body string) string {
		return activeStyle.Tile("◈ "+host.Name, m.hostTileMeta(host.Name), body, width, m.worstHostSeverity(host.Name), false)
	}
	sysInfo := m.sysInfos[host.Name]
	if sysInfo == nil {
		return card(fmt.Sprintf("%s\n%s", mutedStyle.Render("awaiting telemetry"), renderSignalBar(width-4, m.animationFrame+len(host.Name))))
	}

	var b strings.Builder
	// Lead with the worst reading rendered large, so a wall of tiles is scannable
	// without reading any of the small type.
	if headline := m.renderHeadline(host.Name, sysInfo, width-2); headline != "" {
		b.WriteString(indentBlock(headline))
		b.WriteString("\n\n")
	}
	if activeStyle.Rich {
		b.WriteString(richOverviewBody(sysInfo, width))
		return card(b.String())
	}

	cpuUsage := sysInfo.CPU.Usage
	if cpuUsage == "" {
		cpuUsage = "N/A"
	}
	fmt.Fprintf(&b, "CPU   %s\n", accentStyle.Render(cpuUsage))
	b.WriteString(renderNeonProgressBarSev(sysInfo.CPU.UsagePercent, metricBarWidth(width-8), activeThresholds.CPUPct))
	b.WriteString("\n")

	if sysInfo.RAM.Total > 0 {
		fmt.Fprintf(&b, "RAM   %.1f / %.1f GB  %.0f%%\n",
			float64(sysInfo.RAM.Used)/1024,
			float64(sysInfo.RAM.Total)/1024,
			sysInfo.RAM.UsagePercent)
		b.WriteString(renderNeonProgressBarSev(sysInfo.RAM.UsagePercent, metricBarWidth(width-8), activeThresholds.RAMPct))
		b.WriteString("\n")
	} else {
		b.WriteString("RAM   N/A\n")
	}

	if len(sysInfo.Disk) > 0 {
		disk := sysInfo.Disk[0]
		fmt.Fprintf(&b, "DISK  %s / %s  %s\n", disk.Used, disk.Size, disk.UsagePercent)
	} else {
		b.WriteString("DISK  N/A\n")
	}

	if len(sysInfo.GPUs) > 0 {
		var totalVRAM, usedVRAM, totalUtil int
		for _, gpu := range sysInfo.GPUs {
			totalVRAM += gpu.VRAMTotal
			usedVRAM += gpu.VRAMUsed
			totalUtil += gpu.Utilization
		}
		vramPercent := 0.0
		if totalVRAM > 0 {
			vramPercent = (float64(usedVRAM) / float64(totalVRAM)) * 100
		}
		avgUtil := totalUtil / len(sysInfo.GPUs)
		fmt.Fprintf(&b, "GPU   %d%% avg  VRAM %.0f%%\n", avgUtil, vramPercent)
		b.WriteString(renderNeonProgressBarSev(float64(avgUtil), metricBarWidth(width-8), activeThresholds.GPUPct))
	} else {
		b.WriteString(mutedStyle.Render("GPU   not detected"))
	}

	return card(b.String())
}

func renderDashboardWithHistory(hostName string, info *internal.SystemInfo, history metricHistory, updateInterval time.Duration, lastUpdate time.Time, width, height int, multiHost bool, frame int) string {
	var b strings.Builder

	var nav []keyHint
	if multiHost {
		nav = append(nav, keyHint{Key: "n", Label: "next"}, keyHint{Key: "t", Label: "overview"})
	}
	nav = append(nav, keyHint{Key: "g", Label: "grid"}, keyHint{Key: "s", Label: "shell"})
	hero := heroInfo{
		Stats: []string{
			"v" + internal.ShortVersion(),
			"refreshed " + lastUpdate.Format("15:04:05"),
			"interval " + formatInterval(updateInterval),
		},
		Keys: dashboardKeys(nav...),
	}

	header := renderHeroHeader("RIGWATCH // "+hostName, hero, width, frame)
	b.WriteString(header)
	b.WriteString("\n\n")

	b.WriteString(renderMetricsGrid(info, history, width, false))

	out := b.String()
	// Hard guard: never emit more rows than the terminal has, so a tall host
	// can't run off the bottom border.
	if height > 0 {
		out = clampToHeight(out, height)
	}
	return out
}

// clampToHeight trims rendered output so it never exceeds height terminal rows.
func clampToHeight(s string, height int) string {
	if height <= 0 {
		return s
	}
	lines := strings.Split(s, "\n")
	if len(lines) <= height {
		return s
	}
	return strings.Join(lines[:height], "\n")
}

// extendedProcessRows is the process-panel height (header + rows) used in the
// single-host view, where there is room for a real top-process list instead of
// the column-balanced count the compact quad layout uses.
const extendedProcessRows = 9

// stackPanels joins whole panels top to bottom within maxLines rows (0 = no
// limit). A panel that does not fit is left out rather than cut through its
// middle, and a shorter one further down may still take the space; the first
// panel always stays, so a column is never empty.
func stackPanels(panels []string, maxLines int) string {
	if maxLines <= 0 {
		return strings.Join(panels, "\n")
	}
	kept := make([]string, 0, len(panels))
	used := 0
	for i, panel := range panels {
		height := countRenderedLines(panel)
		if i > 0 && used+height > maxLines {
			continue
		}
		kept = append(kept, panel)
		used += height
	}
	return strings.Join(kept, "\n")
}

// renderMetricsGrid lays out the metric panels. When extended is true (single-
// host view only) it also includes the swap, load-average, disk-I/O and fan
// panels; when false the output is identical to the compact quad layout.
func renderMetricsGrid(info *internal.SystemInfo, history metricHistory, width int, extended bool) string {
	return renderMetricsGridFit(info, history, width, extended, 0)
}

// withStatusPanels adds the alert and insight panels to a column: each at its
// head when it has something to report, and at its foot when it is only saying
// that all is well, so good news never takes the best spot on the screen.
func withStatusPanels(column []string, info *internal.SystemInfo, insights []Insight, width int) []string {
	var lead, tail []string
	place := func(panel string, hasNews bool) {
		if hasNews {
			lead = append(lead, panel)
		} else {
			tail = append(tail, panel)
		}
	}
	place(renderAlertsSection(info, width), len(hostAlerts(info, activeThresholds)) > 0)
	place(renderInsightsSection(insights, width), len(insights) > 0)
	return append(append(lead, column...), tail...)
}

// renderMetricsGridFit is renderMetricsGrid confined to maxLines rows (0 = no
// limit): each column keeps the panels that fit whole, most important first.
func renderMetricsGridFit(info *internal.SystemInfo, history metricHistory, width int, extended bool, maxLines int) string {
	cpu, gpus, ram := info.CPU, info.GPUs, info.RAM
	disks, temps, network, processes := info.Disk, info.Temps, info.Network, info.Processes

	if width >= 156 {
		cardWidth := clampInt((width-8)/3, 46, 68)
		left := []string{
			renderCPUSectionWithHistory(cpu, history.CPU, cardWidth, extended),
			renderDiskSection(disks, cardWidth),
		}
		middle := []string{
			renderGPUSummarySectionWithHistory(gpus, history.GPU, history.VRAM, cardWidth, extended),
			renderRAMSectionWithHistory(ram, history.RAM, cardWidth, extended),
			renderTemperatureSection(temps, gpus, history.Temp, cardWidth),
		}
		right := []string{renderNetworkSection(network, history, cardWidth, extended)}
		if extended {
			if len(gpus) > 0 {
				middle = append(middle, renderGPUProcessSection(info.GPUProcs, cardWidth))
			}
			left = withStatusPanels(append(left, renderDiskIOSection(info.DiskIO, cardWidth)), info, history.Insights, cardWidth)
			middle = append(middle, renderSwapSection(info.Swap, cardWidth))
			right = append(right,
				renderProcessSectionWithRows(processes, cardWidth, extendedProcessRows),
				renderLoadSection(info.Load, cpu.Count, cardWidth),
				renderFanSection(info.Fans, history.Fans, cardWidth))
		} else {
			right = append(right, renderProcessSection(processes, cardWidth))
		}
		return joinGridCells([]string{stackPanels(left, maxLines), stackPanels(middle, maxLines), stackPanels(right, maxLines)}) + "\n"
	}

	// The graphical bodies carry their detail in bars rather than in long text
	// rows, so they hold up in a narrower card and two columns fit sooner.
	twoColumns := 104
	if activeStyle.Rich {
		twoColumns = 94
	}
	if width >= twoColumns {
		cardWidth := clampInt((width-6)/2, 46, 68)
		leftWidth := clampInt(cardWidth-2, 38, 120)
		left := []string{
			renderCPUSectionWithHistory(cpu, history.CPU, leftWidth, extended),
			renderDiskSection(disks, leftWidth),
			renderNetworkSection(network, history, leftWidth, extended),
		}
		rightPrefixPanels := []string{
			renderGPUSummarySectionWithHistory(gpus, history.GPU, history.VRAM, cardWidth, extended),
			renderRAMSectionWithHistory(ram, history.RAM, cardWidth, extended),
			renderTemperatureSection(temps, gpus, history.Temp, cardWidth),
		}
		if extended {
			left = withStatusPanels(append(left, renderDiskIOSection(info.DiskIO, leftWidth)), info, history.Insights, leftWidth)
			rightPrefixPanels = append(rightPrefixPanels, renderProcessSectionWithRows(processes, cardWidth, extendedProcessRows))
			if len(gpus) > 0 {
				rightPrefixPanels = append(rightPrefixPanels, renderGPUProcessSection(info.GPUProcs, cardWidth))
			}
			rightPrefixPanels = append(rightPrefixPanels, renderSwapSection(info.Swap, cardWidth), renderLoadSection(info.Load, cpu.Count, cardWidth), renderFanSection(info.Fans, history.Fans, cardWidth))
			return lipgloss.JoinHorizontal(lipgloss.Top, stackPanels(left, maxLines), "    ", stackPanels(rightPrefixPanels, maxLines)) + "\n"
		}
		leftColumn := stackPanels(left, maxLines)
		rightPrefix := stackPanels(rightPrefixPanels, maxLines)
		// The process list takes whatever the right column has left to match the
		// left one's height, and is dropped when that is not even a header row.
		rightColumn := rightPrefix
		if processRows := countRenderedLines(leftColumn) - countRenderedLines(rightPrefix) - 2; processRows >= 1 || maxLines <= 0 {
			rightColumn += "\n" + renderProcessSectionWithRows(processes, cardWidth, max(1, processRows))
		}
		return lipgloss.JoinHorizontal(lipgloss.Top, leftColumn, "    ", rightColumn) + "\n"
	}

	cardWidth := clampInt(width-2, 42, 90)
	stack := []string{
		renderCPUSectionWithHistory(cpu, history.CPU, cardWidth, extended),
		renderGPUSummarySectionWithHistory(gpus, history.GPU, history.VRAM, cardWidth, extended),
		renderRAMSectionWithHistory(ram, history.RAM, cardWidth, extended),
		renderTemperatureSection(temps, gpus, history.Temp, cardWidth),
		renderDiskSection(disks, cardWidth),
		renderNetworkSection(network, history, cardWidth, extended),
	}
	if extended {
		stack = append(stack, renderProcessSectionWithRows(processes, cardWidth, extendedProcessRows))
		if len(gpus) > 0 {
			stack = append(stack, renderGPUProcessSection(info.GPUProcs, cardWidth))
		}
		stack = append(stack,
			renderSwapSection(info.Swap, cardWidth),
			renderLoadSection(info.Load, cpu.Count, cardWidth),
			renderDiskIOSection(info.DiskIO, cardWidth),
			renderFanSection(info.Fans, history.Fans, cardWidth))
		stack = withStatusPanels(stack, info, history.Insights, cardWidth)
	} else {
		stack = append(stack, renderProcessSection(processes, cardWidth))
	}
	return stackPanels(stack, maxLines) + "\n"
}

func renderCPUSectionWithHistory(cpu internal.CPUInfo, history []float64, width int, extended bool) string {
	var b strings.Builder
	barWidth := metricBarWidth(width - 12)
	usagePercent := cpu.UsagePercent
	if usagePercent == 0 && strings.HasSuffix(cpu.Usage, "%") {
		if parsed, err := strconv.ParseFloat(strings.TrimSuffix(cpu.Usage, "%"), 64); err == nil {
			usagePercent = parsed
		}
	}

	var parts []string
	if cpu.Model != "" {
		parts = append(parts, abbreviateCPUModel(cpu.Model, clampInt(width-26, 24, 80)))
	}
	if cpu.Count != "" {
		parts = append(parts, fmt.Sprintf("%sc", cpu.Count))
	}
	cpuSev := severityFor(usagePercent, activeThresholds.CPUPct)
	if activeStyle.Rich {
		return renderPanelMeta("CPU LOAD", cpuMeta(cpu, width),
			richCPUBody(cpu, usagePercent, cpuSev, history, width, extended), width, cpuSev)
	}
	parts = append(parts, severityStyle(cpuSev, accentStyle).Render(cpu.Usage))
	b.WriteString(panelTextStyle.Render(strings.Join(parts, "  •  ")))
	b.WriteString("\n")
	b.WriteString(renderNeonProgressBarSev(usagePercent, barWidth, activeThresholds.CPUPct))
	if len(history) > 1 {
		b.WriteString("\n")
		b.WriteString(renderLabeledTrend("TREND ", history, barWidth, trendRows(extended), activeThresholds.CPUPct))
	}

	if len(cpu.Cores) > 0 {
		b.WriteString("\n")
		b.WriteString(renderCoreMiniGraphs(cpu.Cores, width))
	}

	return renderPanelSev("CPU LOAD", b.String(), width, cpuSev)
}

func renderCoreMiniGraphs(cores []internal.CPUCoreInfo, width int) string {
	if len(cores) == 0 {
		return ""
	}

	innerWidth := clampInt(width-4, 28, 116)
	cellWidth := 14
	cols := clampInt(innerWidth/(cellWidth+1), 1, 8)
	barWidth := clampInt(cellWidth-4, 6, 10)

	rows := make([]string, 0, (len(cores)+cols-1)/cols)
	for i := 0; i < len(cores); i += cols {
		cells := make([]string, 0, cols)
		for j := 0; j < cols && i+j < len(cores); j++ {
			core := cores[i+j]
			cell := fmt.Sprintf("%02d %s", core.Index, renderHalfHeightGradientBarSev(core.UsagePercent, barWidth, activeThresholds.CPUPct))
			cells = append(cells, cell)
		}
		rows = append(rows, strings.Join(cells, " "))
	}

	return strings.Join(rows, "\n")
}

func renderGPUSummarySectionWithHistory(gpus []internal.GPUInfo, gpuHistory []float64, vramHistory []float64, width int, extended bool) string {
	if len(gpus) == 0 {
		return renderPanel("GPU", mutedStyle.Render("not detected"), clampInt(width, 42, 90))
	}

	var totalVRAM, usedVRAM int
	var totalUtil, maxTemp, totalPower, totalPowerLimit int
	for _, gpu := range gpus {
		totalVRAM += gpu.VRAMTotal
		usedVRAM += gpu.VRAMUsed
		totalUtil += gpu.Utilization
		totalPower += gpu.PowerDraw
		totalPowerLimit += gpu.PowerLimit
		if gpu.Temperature > maxTemp {
			maxTemp = gpu.Temperature
		}
	}

	avgUtil := float64(totalUtil) / float64(len(gpus))
	vramPercent := 0.0
	if totalVRAM > 0 {
		vramPercent = (float64(usedVRAM) / float64(totalVRAM)) * 100
	}

	barWidth := metricBarWidth(width - 8)
	name := truncateVisible(gpus[0].Name, clampInt(width-18, 16, 42))
	if len(gpus) > 1 {
		name = fmt.Sprintf("%d GPUs", len(gpus))
	}

	utilSev := severityFor(avgUtil, activeThresholds.GPUPct)
	tempSev := severityFor(float64(maxTemp), activeThresholds.GPUTempC)
	panelSev := utilSev
	if tempSev > panelSev {
		panelSev = tempSev
	}
	if activeStyle.Rich {
		panelWidth := clampInt(width, 42, 90)
		totals := totalGPUs(gpus)
		return renderPanelMeta("GPU", gpuMeta(gpus, totals, panelWidth),
			richGPUBody(gpus, totals, gpuHistory, vramHistory, panelWidth, extended), panelWidth, panelSev)
	}

	var b strings.Builder
	utilStr := severityStyle(utilSev, mutedStyle).Render(fmt.Sprintf("util %.0f%%", avgUtil))
	tempStr := severityStyle(tempSev, mutedStyle).Render(fmt.Sprintf("%d°C", maxTemp))
	fmt.Fprintf(&b, "%s  %s  vram %.0f%%  %dW  %s\n", mutedStyle.Render(name), utilStr, vramPercent, totalPower, tempStr)
	b.WriteString(accentStyle.Render("UTIL "))
	b.WriteString(renderNeonProgressBarSev(avgUtil, barWidth, activeThresholds.GPUPct))
	// Integrated and legacy GPUs report no dedicated VRAM; a permanently empty
	// bar would only read as "0% used".
	if totalVRAM > 0 {
		b.WriteString("\n")
		b.WriteString(accentStyle.Render("VRAM "))
		b.WriteString(renderNeonProgressBar(vramPercent, barWidth))
	}
	// The power-draw bar is shown only in the roomy single-host (extended) view;
	// the compact grid keeps the GPU panel short so columns stay aligned.
	if extended && totalPowerLimit > 0 {
		powerPct := float64(totalPower) / float64(totalPowerLimit) * 100
		// The bar gives up the readout's width; at full width the pair overran
		// the panel and the wattage was cut off.
		readout := fmt.Sprintf(" %d/%dW", totalPower, totalPowerLimit)
		b.WriteString("\n")
		b.WriteString(accentStyle.Render("PWR  "))
		b.WriteString(renderNeonProgressBar(powerPct, max(8, barWidth-len(readout))))
		b.WriteString(mutedStyle.Render(readout))
	}
	if extended {
		if line := renderGPUClockLine(gpus, max(barWidth-22, 8)); line != "" {
			b.WriteString("\n")
			b.WriteString(line)
		}
	}
	if len(gpuHistory) > 1 {
		b.WriteString("\n")
		b.WriteString(renderLabeledTrend("HIST ", gpuHistory, barWidth, trendRows(extended), activeThresholds.GPUPct))
	}
	if len(vramHistory) > 1 && totalVRAM > 0 {
		b.WriteString("\n")
		b.WriteString(renderLabeledTrend("VRAM ", vramHistory, barWidth, trendRows(extended), Threshold{}))
	}

	return renderPanelSev("GPU", b.String(), clampInt(width, 42, 90), panelSev)
}

func renderRAMSectionWithHistory(ram internal.RAMInfo, history []float64, width int, extended bool) string {
	var b strings.Builder
	totalGB := float64(ram.Total) / 1024.0
	usedGB := float64(ram.Used) / 1024.0
	barWidth := metricBarWidth(width - 8)

	ramSev := SevOK
	if activeStyle.Rich && ram.Total > 0 {
		ramSev = severityFor(ram.UsagePercent, activeThresholds.RAMPct)
		body := richHero(fmt.Sprintf("%.1f%%", ram.UsagePercent), ramSev, ram.UsagePercent, activeThresholds.RAMPct,
			fmt.Sprintf("%.1f / %.1f GB", usedGB, totalGB), width-2)
		if len(history) > 1 {
			body += "\n" + indentBlock(renderSparklineRows(history, width-4, graphRows(extended), activeThresholds.RAMPct))
		}
		return renderPanelMeta("RAM MATRIX", joinMeta(fmt.Sprintf("%.1f GB free", totalGB-usedGB)), body, width, ramSev)
	}
	if ram.Total > 0 {
		ramSev = severityFor(ram.UsagePercent, activeThresholds.RAMPct)
		line := fmt.Sprintf("%.1f GB / %.1f GB (%.1f%%)", usedGB, totalGB, ram.UsagePercent)
		b.WriteString(severityStyle(ramSev, panelTextStyle).Render(line))
		b.WriteString("\n")
		b.WriteString(renderNeonProgressBarSev(ram.UsagePercent, barWidth, activeThresholds.RAMPct))
		if len(history) > 1 {
			b.WriteString("\n")
			b.WriteString(renderLabeledTrend("TREND ", history, barWidth, trendRows(extended), activeThresholds.RAMPct))
		}
	} else {
		b.WriteString(mutedStyle.Render("RAM telemetry unavailable"))
	}

	return renderPanelSev("RAM MATRIX", b.String(), width, ramSev)
}

func renderDiskSection(disks []internal.DiskInfo, width int) string {
	var b strings.Builder
	mountWidth := 12
	sizeWidth := 13
	percentWidth := 4
	labelWidth := mountWidth + 1 + sizeWidth + 1 + percentWidth + 1
	barWidth := clampInt(width-2-labelWidth, 8, 44)

	if len(disks) == 0 {
		return renderPanel("DISK ARRAY", mutedStyle.Render("disk telemetry unavailable"), width)
	}

	panelSev := SevOK
	for i, disk := range disks {
		usageStr := strings.TrimSuffix(disk.UsagePercent, "%")
		usagePercent := 0.0
		if val, err := strconv.ParseFloat(usageStr, 64); err == nil {
			usagePercent = val
		}

		mount := truncateVisible(disk.MountPoint, mountWidth)
		size := truncateVisible(fmt.Sprintf("%s/%s", disk.Used, disk.Size), sizeWidth)
		// Pad before styling so ANSI codes don't throw off the column width.
		diskSev := severityFor(usagePercent, activeThresholds.DiskPct)
		if diskSev > panelSev {
			panelSev = diskSev
		}
		pct := severityStyle(diskSev, panelTextStyle).Render(fmt.Sprintf("%*s", percentWidth, disk.UsagePercent))
		fmt.Fprintf(&b, "%-*s %-*s %s %s",
			mountWidth, mount, sizeWidth, size, pct, renderThinLineGraphSev(usagePercent, barWidth, activeThresholds.DiskPct))
		if i != len(disks)-1 {
			b.WriteString("\n")
		}
	}

	meta := fmt.Sprintf("%d volumes", len(disks))
	if len(disks) == 1 {
		meta = "1 volume"
	}
	return renderPanelMeta("DISK ARRAY", joinMeta(meta), b.String(), width, panelSev)
}

func renderNetworkSection(network []internal.NetworkInfo, history metricHistory, width int, extended bool) string {
	if len(network) == 0 {
		return renderPanel("NETWORK I/O", mutedStyle.Render("network telemetry warming up"), width)
	}
	if activeStyle.Rich {
		return renderPanelMeta("NETWORK I/O", networkMeta(network),
			richNetworkBody(network, history.NetRX, history.NetTX, width, extended), width, SevOK)
	}

	var b strings.Builder
	// Header row
	b.WriteString(mutedStyle.Render(fmt.Sprintf("%-10s  %-11s  %-11s", "IFACE", "RX", "TX")))
	b.WriteString("\n")
	limit := min(len(network), 4)
	barWidth := clampInt(width-39, 4, 32)
	maxRate := 125.0 * 1024 * 1024 // 125 MB/s ≈ 1 Gbps fills the bar
	for i := 0; i < limit; i++ {
		iface := network[i]
		pct := ioRatePercent(float64(iface.RXBps+iface.TXBps), maxRate)
		bar := renderThinLineGraph(pct, barWidth)
		fmt.Fprintf(&b, "%-10s  %-11s  %-11s %s",
			truncateVisible(iface.Name, 10), formatBytesPerSecond(iface.RXBps), formatBytesPerSecond(iface.TXBps), bar)
		if i != limit-1 {
			b.WriteString("\n")
		}
	}
	return renderPanel("NETWORK I/O", b.String(), width)
}

func renderSwapSection(swap internal.SwapInfo, width int) string {
	var b strings.Builder
	swapSev := SevOK
	if swap.Total > 0 {
		usedGB := float64(swap.Used) / 1024.0
		totalGB := float64(swap.Total) / 1024.0
		swapSev = severityFor(swap.UsagePercent, activeThresholds.SwapPct)
		if activeStyle.Rich {
			body := richHero(fmt.Sprintf("%.1f%%", swap.UsagePercent), swapSev, swap.UsagePercent, activeThresholds.SwapPct,
				fmt.Sprintf("%.1f / %.1f GB", usedGB, totalGB), width-2)
			return renderPanelSev("SWAP", body, width, swapSev)
		}
		line := fmt.Sprintf("%.1f GB / %.1f GB (%.1f%%)", usedGB, totalGB, swap.UsagePercent)
		b.WriteString(severityStyle(swapSev, panelTextStyle).Render(line))
		b.WriteString("\n")
		b.WriteString(renderNeonProgressBarSev(swap.UsagePercent, metricBarWidth(width-8), activeThresholds.SwapPct))
	} else {
		b.WriteString(mutedStyle.Render("no swap configured"))
	}
	return renderPanelSev("SWAP", b.String(), width, swapSev)
}

// renderLoadSection shows the load averages. cores is the host's CPU count as
// reported ("32"); when it is known, styles with graphical bodies draw each
// average as a share of the cores it could keep busy.
func renderLoadSection(load internal.LoadInfo, cores string, width int) string {
	if n, err := strconv.Atoi(strings.TrimSpace(cores)); err == nil && n > 0 && activeStyle.Rich {
		meta := fmt.Sprintf("%d cores", n)
		if load.Total > 0 {
			meta = fmt.Sprintf("%d running · %d tasks", load.Running, load.Total)
		}
		return renderPanelMeta("LOAD AVG", joinMeta(meta), richLoadBody(load, n, width), width, SevOK)
	}
	var b strings.Builder
	b.WriteString(mutedStyle.Render(fmt.Sprintf("%-7s %-7s %-7s", "1 MIN", "5 MIN", "15 MIN")))
	b.WriteString("\n")
	// Pad before styling: the ANSI codes accentStyle adds would otherwise be
	// counted by the width verb and push the following columns out of line.
	fmt.Fprintf(&b, "%s %-7s %-7s",
		accentStyle.Render(fmt.Sprintf("%-7.2f", load.Load1)),
		fmt.Sprintf("%.2f", load.Load5),
		fmt.Sprintf("%.2f", load.Load15))
	meta := ""
	if load.Total > 0 {
		meta = fmt.Sprintf("%d tasks", load.Total)
		b.WriteString("\n")
		b.WriteString(mutedStyle.Render(fmt.Sprintf("%d running / %d total tasks", load.Running, load.Total)))
	}
	return renderPanelMeta("LOAD AVG", joinMeta(meta), b.String(), width, SevOK)
}

func renderDiskIOSection(diskIO []internal.DiskIOInfo, width int) string {
	if len(diskIO) == 0 {
		return renderPanel("DISK I/O", mutedStyle.Render("disk I/O warming up"), width)
	}

	// Aggregate totals, and surface the busiest devices.
	var totalRead, totalWrite uint64
	for _, dev := range diskIO {
		totalRead += dev.ReadBps
		totalWrite += dev.WriteBps
	}

	busiest := make([]internal.DiskIOInfo, len(diskIO))
	copy(busiest, diskIO)
	sort.Slice(busiest, func(i, j int) bool {
		return busiest[i].ReadBps+busiest[i].WriteBps > busiest[j].ReadBps+busiest[j].WriteBps
	})

	var b strings.Builder
	fmt.Fprintf(&b, "TOTAL  %s %s   %s %s\n",
		mutedStyle.Render("R"), accentStyle.Render(formatBytesPerSecond(totalRead)),
		mutedStyle.Render("W"), accentStyle.Render(formatBytesPerSecond(totalWrite)))
	b.WriteString(mutedStyle.Render(fmt.Sprintf("%-10s  %-11s  %-11s", "DEVICE", "READ", "WRITE")))
	barWidth := clampInt(width-39, 4, 32)
	maxRate := 2.0 * 1024 * 1024 * 1024 // 2 GB/s fills the bar (NVMe-class)
	limit := min(len(busiest), 3)
	for i := 0; i < limit; i++ {
		dev := busiest[i]
		pct := ioRatePercent(float64(dev.ReadBps+dev.WriteBps), maxRate)
		b.WriteString("\n")
		fmt.Fprintf(&b, "%-10s  %-11s  %-11s %s",
			truncateVisible(dev.Device, 10), formatBytesPerSecond(dev.ReadBps), formatBytesPerSecond(dev.WriteBps), renderThinLineGraph(pct, barWidth))
	}
	return renderPanel("DISK I/O", b.String(), width)
}

// maxFanRPM is the full-scale reference for fan trend bars, so bar height tracks
// RPM level (a steady fan reads flat, a ramping fan trends up).
const maxFanRPM = 3000.0

func renderFanSection(fans []internal.FanInfo, fanHistory map[string][]float64, width int) string {
	if len(fans) == 0 {
		return renderPanel("FANS", mutedStyle.Render("no fans detected"), width)
	}
	const nameWidth, rpmWidth = 12, 8 // rpmWidth fits "9999 RPM"
	sparkWidth := clampInt(width-4-nameWidth-1-rpmWidth-1, 5, 24)

	var b strings.Builder
	for i, fan := range fans {
		if i != 0 {
			b.WriteString("\n")
		}
		spark := emptyBarStyle.Render(strings.Repeat(brailleBaseline, sparkWidth))
		if hist := fanHistory[fan.Name]; len(hist) > 1 {
			norm := make([]float64, len(hist))
			for j, rpm := range hist {
				norm[j] = rpm / maxFanRPM * 100
			}
			spark = renderSparkline(norm, sparkWidth)
		}
		fmt.Fprintf(&b, "%-*s %s %s",
			nameWidth, truncateVisible(fan.Name, nameWidth),
			accentStyle.Render(fmt.Sprintf("%4d RPM", fan.RPM)),
			spark)
	}
	meta := fmt.Sprintf("%d fans", len(fans))
	if len(fans) == 1 {
		meta = "1 fan"
	}
	return renderPanelMeta("FANS", joinMeta(meta), b.String(), width, SevOK)
}

func renderTemperatureSection(temps []internal.TemperatureInfo, gpus []internal.GPUInfo, history []float64, width int) string {
	// Surface GPU temperature first so the accelerator's heat is always visible
	// next to the hwmon/thermal-zone sensors, then fall through to the rest.
	type tempRow struct {
		name    string
		celsius float64
	}
	rows := make([]tempRow, 0, len(gpus)+len(temps))
	for _, g := range gpus {
		if g.Temperature <= 0 {
			continue
		}
		name := "GPU"
		if len(gpus) > 1 {
			name = "GPU " + g.Index
		}
		rows = append(rows, tempRow{name: name, celsius: float64(g.Temperature)})
	}
	for _, temp := range temps {
		rows = append(rows, tempRow{name: temp.Name, celsius: temp.Celsius})
	}

	if len(rows) == 0 {
		return renderPanel("TEMPERATURES", mutedStyle.Render("temperature telemetry unavailable"), width)
	}

	var b strings.Builder
	// Header row
	b.WriteString(mutedStyle.Render(fmt.Sprintf("%-12s  %s", "SENSOR", "TEMP")))
	b.WriteString("\n")
	limit := min(len(rows), 5)
	barWidth := clampInt(width-25, 4, 40)
	panelSev := SevOK
	hottest := 0.0
	for _, row := range rows {
		hottest = math.Max(hottest, row.celsius)
	}
	for i := 0; i < limit; i++ {
		row := rows[i]
		rawValue := fmt.Sprintf("%-6s", fmt.Sprintf("%.1f°C", row.celsius))
		// GPU sensors use the dedicated GPU temperature thresholds; everything
		// else uses the general temperature thresholds.
		tempThreshold := activeThresholds.TempC
		if strings.HasPrefix(row.name, "GPU") {
			tempThreshold = activeThresholds.GPUTempC
		}
		tempSev := severityFor(row.celsius, tempThreshold)
		if tempSev > panelSev {
			panelSev = tempSev
		}
		styledValue := severityStyle(tempSev, successStyle).Render(rawValue)
		// Celsius is already on a 0-100 scale, so the threshold pair (also in °C)
		// maps straight onto the bar's severity ramp.
		pct := math.Min(100, row.celsius)
		bar := renderThinLineGraphSev(pct, barWidth, tempThreshold)
		fmt.Fprintf(&b, "%-12s  %s %s", truncateVisible(row.name, 12), styledValue, bar)
		if i != limit-1 {
			b.WriteString("\n")
		}
	}

	// Peak-temperature trend (max across CPU + GPU sensors, tracked per host).
	if len(history) > 1 {
		b.WriteString("\n")
		b.WriteString(renderLabeledTrend("TREND ", history, clampInt(width-9, 4, 40), 1, activeThresholds.TempC))
	}

	return renderPanelMeta("TEMPERATURES", joinMeta(fmt.Sprintf("peak %.0f°C", hottest)), b.String(), width, panelSev)
}

func renderProcessSection(processes []internal.ProcessInfo, width int) string {
	return renderProcessSectionWithRows(processes, width, 2)
}

func renderProcessSectionWithRows(processes []internal.ProcessInfo, width int, minRows int) string {
	minRows = max(1, minRows)
	var rows []string
	if len(processes) == 0 {
		rows = append(rows, mutedStyle.Render("process telemetry unavailable"))
	} else if activeStyle.Rich {
		rows = append(rows, mutedStyle.Render(fmt.Sprintf(" %-7s %-18s %5s %5s", "PID", "COMMAND", "CPU%", "MEM%")))
		busiest := 0.0
		for _, proc := range processes {
			busiest = math.Max(busiest, proc.CPUPercent)
		}
		for _, proc := range processes[:min(len(processes), minRows-1)] {
			rows = append(rows, richProcessRow(proc, busiest, width))
		}
	} else {
		// Header row
		rows = append(rows, mutedStyle.Render(fmt.Sprintf("%-7s %-18s %-5s %-5s", "PID", "COMMAND", "CPU%", "MEM%")))
		limit := min(len(processes), minRows-1)
		for i := 0; i < limit; i++ {
			proc := processes[i]
			rows = append(rows, fmt.Sprintf("%-7d %-18s %-5.1f %-5.1f",
				proc.PID, truncateVisible(proc.Command, 18), proc.CPUPercent, proc.MemPercent))
		}
	}
	for len(rows) < minRows {
		rows = append(rows, " ")
	}
	return renderPanel("TOP PROCESSES", strings.Join(rows, "\n"), width)
}

func countRenderedLines(s string) int {
	if s == "" {
		return 0
	}
	return len(strings.Split(s, "\n"))
}

// formatUptime renders a duration compactly: "4d 3h", "3h 12m", or "12m".
func formatUptime(d time.Duration) string {
	if d <= 0 {
		return "0m"
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	default:
		return fmt.Sprintf("%dm", mins)
	}
}

func formatBytesPerSecond(bytes uint64) string {
	units := []string{"B/s", "KB/s", "MB/s", "GB/s"}
	value := float64(bytes)
	unit := 0
	for value >= 1024 && unit < len(units)-1 {
		value /= 1024
		unit++
	}
	if unit == 0 {
		return fmt.Sprintf("%.0f %s", value, units[unit])
	}
	return fmt.Sprintf("%.1f %s", value, units[unit])
}

// renderGPUClockLine shows how close the GPU is to its top clock. With several
// GPUs it reports the one furthest below its maximum, since that is the one
// worth noticing. A throttle reason, when known, is appended in warning color.
func renderGPUClockLine(gpus []internal.GPUInfo, barWidth int) string {
	worst := -1
	worstPct := 101
	for i, g := range gpus {
		if g.MaxClockMHz <= 0 || g.ClockMHz <= 0 {
			continue
		}
		if pct := g.ClockMHz * 100 / g.MaxClockMHz; pct < worstPct {
			worst, worstPct = i, pct
		}
	}
	if worst < 0 {
		return ""
	}
	g := gpus[worst]
	line := accentStyle.Render("CLK  ") + renderNeonProgressBar(float64(worstPct), barWidth) +
		mutedStyle.Render(fmt.Sprintf(" %d/%d MHz", g.ClockMHz, g.MaxClockMHz))
	if len(g.Throttle) > 0 {
		line += " " + warningStyle.Render("▼ "+strings.Join(g.Throttle, ", "))
	}
	return line
}

// renderGPUProcessSection lists the processes using the GPU, busiest first.
func renderGPUProcessSection(procs []internal.GPUProcessInfo, width int) string {
	if len(procs) == 0 {
		return renderPanel("GPU PROCESSES", mutedStyle.Render("no GPU clients visible"), width)
	}
	multi := false
	for _, p := range procs {
		if p.GPU != procs[0].GPU {
			multi = true
			break
		}
	}
	nameWidth := clampInt(width-34, 8, 24)
	header := fmt.Sprintf("%-7s %-*s %8s %5s", "PID", nameWidth, "PROCESS", "VRAM", "UTIL")
	if multi {
		header += "  GPU"
	}
	var b strings.Builder
	b.WriteString(mutedStyle.Render(header))
	limit := min(len(procs), 5)
	for i := 0; i < limit; i++ {
		p := procs[i]
		util := "  –"
		if p.UtilPct >= 0 {
			util = fmt.Sprintf("%3.0f%%", p.UtilPct)
		}
		vram := "       –"
		if p.VRAMMB > 0 {
			vram = fmt.Sprintf("%8s", formatMB(p.VRAMMB))
		}
		row := fmt.Sprintf("%-7d %-*s %s %5s", p.PID, nameWidth, truncateVisible(p.Name, nameWidth), vram, util)
		if multi {
			row += "  " + p.GPU
		}
		b.WriteString("\n")
		b.WriteString(panelTextStyle.Render(row))
	}
	if len(procs) > limit {
		b.WriteString("\n")
		b.WriteString(mutedStyle.Render(fmt.Sprintf("+%d more", len(procs)-limit)))
	}
	return renderPanel("GPU PROCESSES", b.String(), width)
}

// formatMB formats a megabyte count as MB below 1 GB and GB above.
func formatMB(mb int) string {
	if mb >= 1024 {
		return fmt.Sprintf("%.1f GB", float64(mb)/1024)
	}
	return fmt.Sprintf("%d MB", mb)
}

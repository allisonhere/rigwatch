package ui

import (
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/allisonhere/rigwatch/internal"
	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
)

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			for _, client := range m.clients {
				if client != nil {
					_ = client.Close()
				}
			}
			return m, tea.Quit
		}

		// While a connection-manager sub-mode is active, all keys feed it.
		if m.screen == ScreenHostList && m.manageMode != manageNone {
			return m.updateManage(msg)
		}

		// The help overlay is modal: while open, ?/esc/q close it and any other
		// key is swallowed so it can't act on the screen underneath.
		if m.helpVisible {
			switch msg.String() {
			case "?", "esc", "q":
				m.helpVisible = false
			}
			return m, nil
		}

		// The display-mode picker is modal while open.
		if m.modeMenuOpen {
			return m.updateModeMenu(msg)
		}

		// The settings screen owns all key input while it's open.
		if m.screen == ScreenSettings {
			return m.updateSettings(msg)
		}

		// The timeline screen owns key input (scrolling, filtering) while open.
		if m.screen == ScreenTimeline {
			return m.updateTimeline(msg)
		}

		// The connect-time password prompt owns all key input while it's open.
		if m.screen == ScreenPasswordPrompt {
			return m.updatePasswordPrompt(msg)
		}

		// While a host-list filter is being typed, every key belongs to it. The
		// shortcuts below used to see them first, so typing "q" quit the program,
		// space toggled a host instead of entering a space, and enter started
		// connecting instead of applying the filter.
		if m.screen == ScreenHostList && m.list.FilterState() == list.Filtering {
			var cmd tea.Cmd
			m.list, cmd = m.list.Update(msg)
			return m, cmd
		}

		// Host-list management shortcuts.
		if m.screen == ScreenHostList {
			switch msg.String() {
			case "a":
				m.startAddForm()
				return m, textinput.Blink
			case "e":
				if item, ok := m.list.SelectedItem().(hostItem); ok && !item.host.Local {
					m.startEditForm(item.host)
					return m, textinput.Blink
				}
				return m, nil
			case "d":
				if item, ok := m.list.SelectedItem().(hostItem); ok {
					switch {
					case item.host.Managed:
						m.pendingHost = item.host
						m.manageMode = manageConfirmDelete
					case !item.host.Local:
						m.manageMode = manageResult
						m.manageStatus = item.host.Name + " comes from ~/.ssh/config and isn't managed by rigwatch. Edit it there, or press e to save a managed copy."
						m.manageErr = true
					}
				}
				return m, nil
			case "i":
				if item, ok := m.list.SelectedItem().(hostItem); ok && !item.host.Local {
					m.pendingHost = item.host
					m.manageMode = manageBusy
					m.manageStatus = "Scanning host key for " + item.host.Name + "…"
					return m, scanHostKeyCmd(item.host)
				}
				return m, nil
			case "o":
				m.openSettings()
				return m, textinput.Blink
			}
		}

		switch msg.String() {
		case "?":
			m.helpVisible = true
			return m, nil
		case "q":
			for _, client := range m.clients {
				if client != nil {
					_ = client.Close()
				}
			}
			return m, tea.Quit
		case " ":
			if m.screen == ScreenHostList {
				if item, ok := m.list.SelectedItem().(hostItem); ok {
					host := item.host
					found := false
					for i, h := range m.selectedHosts {
						if h.Name == host.Name {
							m.selectedHosts = append(m.selectedHosts[:i], m.selectedHosts[i+1:]...)
							found = true
							break
						}
					}
					if !found {
						m.selectedHosts = append(m.selectedHosts, host)
					}
					m.clampHostIndex()
					m.updateListSelection()
				}
				// Space is fully handled here; don't let it fall through to the
				// list (which would re-render and can shift the viewport).
				return m, nil
			}
		case "enter":
			if m.screen == ScreenQuad && m.headerFocus >= 0 {
				// Activate the focused header toolbar item.
				m.activateHeaderItem()
				return m, nil
			}
			if m.screen == ScreenHostList {
				if len(m.selectedHosts) == 0 {
					if item, ok := m.list.SelectedItem().(hostItem); ok {
						m.selectedHosts = append(m.selectedHosts, item.host)
					}
				}
				if len(m.selectedHosts) > 0 {
					// Collect passwords for any password-auth hosts first, then
					// connect (or connect immediately when none are needed).
					nm, cmd := m.startConnectFlow()
					return nm, cmd
				}
			}
		case "n":
			if m.screen == ScreenQuad {
				layout := paneLayout(m.width, m.height, len(m.selectedHosts), m.quadPage, m.gridTilesPerPage)
				if layout.Pages > 1 {
					m.quadPage = (m.quadPage + 1) % layout.Pages
					m.clampQuadFocus()
					m.resetGridFocus()
					m.quadStatus = ""
				}
			} else if m.screen == ScreenDashboard && len(m.selectedHosts) > 1 {
				m.currentHostIdx = (m.currentHostIdx + 1) % len(m.selectedHosts)
				nextHost := m.selectedHosts[m.currentHostIdx]
				if m.clients[nextHost.Name] == nil {
					return m, m.connectToHost(nextHost)
				}
			}
		case "p":
			if m.screen == ScreenQuad {
				layout := paneLayout(m.width, m.height, len(m.selectedHosts), m.quadPage, m.gridTilesPerPage)
				if layout.Pages > 1 {
					m.quadPage = (m.quadPage - 1 + layout.Pages) % layout.Pages
					m.clampQuadFocus()
					m.resetGridFocus()
					m.quadStatus = ""
				}
			}
		case "tab":
			if m.screen == ScreenQuad {
				m.advanceGridFocus(1)
			}
		case "shift+tab":
			if m.screen == ScreenQuad {
				m.advanceGridFocus(-1)
			}
		case "w":
			if m.screen == ScreenQuad {
				m.saveQuadLayout()
			}
		case "]":
			if m.screen == ScreenQuad {
				m.cycleFocusedHostTheme(1)
				m.armFocusHighlight()
			}
		case "[":
			if m.screen == ScreenQuad {
				m.cycleFocusedHostTheme(-1)
				m.armFocusHighlight()
			}
		case "v":
			if m.screen == ScreenDashboard || m.screen == ScreenOverview || m.screen == ScreenQuad {
				m.openModeMenu()
				return m, nil
			}
		case "e":
			if m.screen == ScreenDashboard || m.screen == ScreenOverview || m.screen == ScreenQuad {
				m.openTimeline()
				return m, nil
			}
		case "y":
			if m.screen == ScreenDashboard || m.screen == ScreenOverview || m.screen == ScreenQuad {
				m.cycleStyle()
				return m, nil
			}
		case "z":
			if m.screen == ScreenDashboard || m.screen == ScreenOverview || m.screen == ScreenQuad {
				m.toggleCalmMode()
				return m, nil
			}
		case "g":
			switch m.screen {
			case ScreenDashboard, ScreenOverview:
				m.screen = ScreenQuad
				m.quadPage = 0
				m.resetGridFocus()
			case ScreenQuad:
				m.screen = ScreenDashboard
			}
		case "esc":
			if m.screen == ScreenQuad {
				m.screen = ScreenDashboard
			}
		case "c":
			if m.screen == ScreenDashboard || m.screen == ScreenOverview || m.screen == ScreenQuad {
				m.screen = ScreenHostList
				m.updateListSelection()
			}
		case "t":
			if m.screen == ScreenDashboard && len(m.selectedHosts) > 1 {
				m.screen = ScreenOverview
			} else if m.screen == ScreenOverview {
				m.screen = ScreenDashboard
			} else if m.screen == ScreenQuad {
				m.screen = ScreenDashboard
			}
		case "s":
			if m.screen == ScreenDashboard {
				if len(m.selectedHosts) > 0 {
					currentHost := m.selectedHosts[m.currentHostIdx]
					m.sshOnExit = currentHost.Name
					for _, client := range m.clients {
						if client != nil {
							_ = client.Close()
						}
					}
					return m, tea.Quit
				}
			}
		}

	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.resizeHostList()

	case ConnectedMsg:
		redial := m.redialing[msg.hostName]
		if !m.hostSelected(msg.hostName) {
			// Deselected while the dial was in flight: nothing wants this
			// connection, and keeping it would leave it open and unpolled.
			delete(m.redialing, msg.hostName)
			if msg.client != nil {
				_ = msg.client.Close()
			}
			return m, nil
		}
		if msg.err != nil {
			delete(m.redialing, msg.hostName)
			if redial {
				// A failed redial of a host that went dark: it stays on screen,
				// marked offline, and the next poll tries again.
				return m, nil
			}
			m.failedHosts[msg.hostName] = msg.err
			// Drop a likely-bad password so re-selecting the host re-prompts.
			delete(m.passwords, msg.hostName)

			for i, h := range m.selectedHosts {
				if h.Name == msg.hostName {
					m.selectedHosts = append(m.selectedHosts[:i], m.selectedHosts[i+1:]...)
					break
				}
			}

			if len(m.selectedHosts) == 0 {
				m.screen = ScreenHostList
				m.updateListSelection()
			} else {
				m.clampHostIndex()
				// The host that just failed may have been the one the connecting
				// screen was waiting on, with the others already reporting.
				m.finishConnecting()
			}
			return m, nil
		}
		if old := m.clients[msg.hostName]; old != nil && old != msg.client {
			if !redial {
				// A second dial of a host that is already connected (cycling
				// past it while the first dial was pending). The live
				// connection may be mid-sample; keep it and drop the spare.
				_ = msg.client.Close()
				return m, nil
			}
			_ = old.Close()
		}
		m.clients[msg.hostName] = msg.client
		// A redial stays marked until the new connection has been sampled.
		// Clearing it here let the next poll redial again while that sample
		// was still running, closing the connection under it, forever.

		// Sample the new host at once, and start the poll loop with the first
		// connection. It used to start only when the connecting screen was left,
		// so a first sample that failed was never retried and the screen hung.
		cmds := []tea.Cmd{m.gatherSysInfoForHost(msg.hostName)}
		if !m.polling {
			m.polling = true
			cmds = append(cmds, m.tick())
		}
		return m, tea.Batch(cmds...)

	case SystemInfoMsg:
		// A sample from a connection that has since been closed (the host was
		// deselected) or replaced (it was redialed) says nothing about the host
		// as it is now, least of all that it failed.
		if current := m.clients[msg.hostName]; current == nil || (msg.client != nil && msg.client != current) {
			return m, nil
		}
		delete(m.redialing, msg.hostName)
		if msg.err != nil {
			m.recordFailure(msg.hostName, msg.err, time.Now())
			return m, nil
		}
		now := time.Now()
		if previous := m.sysInfos[msg.hostName]; previous != nil {
			elapsed := now.Sub(m.lastUpdates[msg.hostName]).Seconds()
			msg.info.Network = rateNetworkInterfaces(previous.Network, msg.info.Network, elapsed)
			msg.info.DiskIO = rateDiskIO(previous.DiskIO, msg.info.DiskIO, elapsed)
			msg.info.GPUProcs = rateGPUProcesses(previous.GPUProcs, msg.info.GPUProcs, elapsed)
		}
		m.sysInfos[msg.hostName] = msg.info
		m.lastUpdates[msg.hostName] = now
		m.appendMetricHistory(msg.hostName, msg.info)
		m.trackAlertOnsets(msg.hostName, msg.info)
		m.recordInsights(msg.hostName, msg.info, now)
		m.finishConnecting()

	case UpdateCheckMsg:
		m.updateInfo = internal.UpdateInfo(msg)

	case TickMsg:
		poll := m.pollHosts()
		return m, tea.Batch(poll, m.tick())

	case AnimationTickMsg:
		m.animationFrame++
		if m.focusFramesLeft > 0 {
			m.focusFramesLeft-- // fade the grid focus highlight when idle
		}
		cmds := []tea.Cmd{animationTick()}
		// Start the spinner's self-tick only while it's actually on screen.
		if m.spinnerActive() && !m.spinnerRunning {
			m.spinnerRunning = true
			cmds = append(cmds, m.spinner.Tick)
		}
		return m, tea.Batch(cmds...)

	case hostSavedMsg:
		if msg.err != nil {
			m.manageStatus = msg.err.Error()
			m.manageErr = true
			m.manageMode = manageForm
			m.installAfterSave = false
			return m, nil
		}
		m.reloadHosts()
		if m.installAfterSave {
			m.installAfterSave = false
			host := m.pendingHost
			m.manageMode = manageBusy
			m.manageStatus = "Scanning host key for " + host.Name + "…"
			return m, scanHostKeyCmd(host)
		}
		m.resetManage()
		return m, nil

	case hostDeletedMsg:
		if msg.err != nil {
			m.manageMode = manageResult
			m.manageStatus = msg.err.Error()
			m.manageErr = true
			return m, nil
		}
		m.reloadHosts()
		m.resetManage()
		return m, nil

	case keyScanMsg:
		if msg.err != nil {
			m.manageMode = manageResult
			m.manageStatus = msg.err.Error()
			m.manageErr = true
			return m, nil
		}
		m.pendingHostKey = msg.key
		m.pendingFingerprint = msg.fingerprint
		m.manageMode = manageHostKeyConfirm
		return m, nil

	case testConnectedMsg:
		if m.manageMode != manageForm {
			return m, nil
		}
		if msg.err != nil {
			m.manageStatus = "✗ " + msg.err.Error()
			m.manageErr = true
		} else {
			m.manageStatus = "✓ Connection OK"
			m.manageErr = false
		}
		return m, nil

	case keyInstalledMsg:
		m.manageMode = manageResult
		if msg.err != nil {
			m.manageStatus = "Key installation failed: " + msg.err.Error()
			m.manageErr = true
		} else {
			m.manageStatus = "✓ Public key installed on " + m.pendingHost.Name
			m.manageErr = false
		}
		return m, nil
	}

	var spinnerCmd tea.Cmd
	m.spinner, spinnerCmd = m.spinner.Update(msg)
	if !m.spinnerActive() {
		// Spinner is off screen: drop its self-rescheduling tick so we stop
		// repainting the whole UI while idle. The animation tick restarts it
		// when the spinner becomes visible again.
		spinnerCmd = nil
		m.spinnerRunning = false
	}

	if m.screen == ScreenHostList {
		switch m.manageMode {
		case manageForm:
			// The Auth row (focus == len(formInputs)) is a toggle, not a text
			// input, so there's no input to forward non-key messages to.
			if m.formFocus >= len(m.formInputs) {
				return m, spinnerCmd
			}
			var cmd tea.Cmd
			m.formInputs[m.formFocus], cmd = m.formInputs[m.formFocus].Update(msg)
			return m, tea.Batch(spinnerCmd, cmd)
		case managePassword:
			var cmd tea.Cmd
			m.passwordInput, cmd = m.passwordInput.Update(msg)
			return m, tea.Batch(spinnerCmd, cmd)
		case manageNone:
			var listCmd tea.Cmd
			m.list, listCmd = m.list.Update(msg)
			return m, tea.Batch(spinnerCmd, listCmd)
		}
		return m, spinnerCmd
	}

	return m, spinnerCmd
}

// spinnerActive reports whether the spinner is currently on screen. It is shown
// on the connecting screen, the manage "busy" screen, and the dashboard while
// the current host's telemetry hasn't arrived yet (which falls back to the
// connecting view). Everywhere else it's hidden, so its tick can be paused.
func (m Model) spinnerActive() bool {
	switch m.screen {
	case ScreenConnecting:
		return true
	case ScreenHostList:
		return m.manageMode == manageBusy
	case ScreenDashboard:
		if len(m.selectedHosts) > 0 && m.currentHostIdx < len(m.selectedHosts) {
			host := m.selectedHosts[m.currentHostIdx]
			return m.clients[host.Name] == nil || m.sysInfos[host.Name] == nil
		}
		return true
	}
	return false
}

// finishConnecting leaves the connecting screen once the lead host is reporting.
func (m *Model) finishConnecting() {
	if m.screen != ScreenConnecting || len(m.selectedHosts) == 0 {
		return
	}
	lead := m.selectedHosts[0]
	if m.clients[lead.Name] == nil || m.sysInfos[lead.Name] == nil {
		return
	}
	m.screen = m.postConnectScreen
	if m.screen == ScreenHostList || m.screen == ScreenConnecting {
		m.screen = ScreenDashboard
	}
}

// hostSelected reports whether the named host is in the current selection.
func (m Model) hostSelected(name string) bool {
	for _, host := range m.selectedHosts {
		if host.Name == name {
			return true
		}
	}
	return false
}

// clampHostIndex keeps the single-host view's index inside the selection after
// hosts are removed from it.
func (m *Model) clampHostIndex() {
	m.currentHostIdx = clampInt(m.currentHostIdx, 0, max(0, len(m.selectedHosts)-1))
}

// pollHosts samples every reachable host and redials the unreachable ones. A
// dropped connection never recovers on its own, and without the redial a host
// that blipped once showed its last sample, as if live, for the rest of the
// session.
func (m *Model) pollHosts() tea.Cmd {
	var cmds []tea.Cmd
	for _, host := range m.selectedHosts {
		client := m.clients[host.Name]
		if client == nil {
			continue // still dialing
		}
		if _, offline := m.hostOffline(host.Name); offline {
			if !m.redialing[host.Name] {
				if m.redialing == nil {
					m.redialing = make(map[string]bool)
				}
				m.redialing[host.Name] = true
				cmds = append(cmds, m.connectToHost(host))
			}
			continue
		}
		name := host.Name
		cmds = append(cmds, func() tea.Msg {
			info, err := internal.GatherSystemInfo(client)
			return SystemInfoMsg{hostName: name, client: client, info: info, err: err}
		})
	}
	return tea.Batch(cmds...)
}

func (m *Model) visibleQuadHostCount() int {
	layout := paneLayout(m.width, m.height, len(m.selectedHosts), m.quadPage, m.gridTilesPerPage)
	return max(0, layout.End-layout.Start)
}

func (m *Model) clampQuadFocus() {
	count := m.visibleQuadHostCount()
	if count == 0 {
		m.quadFocus = 0
		return
	}
	m.quadFocus = clampInt(m.quadFocus, 0, count-1)
}

func (m *Model) moveQuadFocus(delta int) {
	count := m.visibleQuadHostCount()
	if count == 0 {
		m.quadFocus = 0
		return
	}
	m.quadFocus = (m.quadFocus + delta + count) % count
}

// armFocusHighlight lights the grid focus highlight for focusHoldFrames ticks,
// after which the animation tick fades it so it isn't left on a pane.
func (m *Model) armFocusHighlight() {
	m.focusFramesLeft = focusHoldFrames
}

func (m *Model) focusedQuadHost() (internal.SSHHost, bool) {
	layout := paneLayout(m.width, m.height, len(m.selectedHosts), m.quadPage, m.gridTilesPerPage)
	if layout.End <= layout.Start {
		return internal.SSHHost{}, false
	}
	m.clampQuadFocus()
	idx := layout.Start + m.quadFocus
	if idx < layout.Start || idx >= layout.End || idx >= len(m.selectedHosts) {
		return internal.SSHHost{}, false
	}
	return m.selectedHosts[idx], true
}

// saveQuadLayout persists the current grid (selected hosts, in order, plus the
// active page) so it can be restored on the next launch. Feedback is surfaced
// via quadStatus in the grid subtitle.
func (m *Model) saveQuadLayout() {
	if len(m.selectedHosts) == 0 {
		m.quadStatus = "nothing to save"
		return
	}
	names := make([]string, len(m.selectedHosts))
	for i, h := range m.selectedHosts {
		names[i] = h.Name
	}
	if err := SaveLayoutPreferences(LayoutPreferences{Hosts: names, Page: m.quadPage, TilesPerPage: m.gridTilesPerPage}); err != nil {
		m.quadStatus = "save failed: " + err.Error()
		return
	}
	m.quadStatus = fmt.Sprintf("✓ layout saved (%d hosts)", len(names))
}

func (m *Model) cycleFocusedHostTheme(delta int) {
	host, ok := m.focusedQuadHost()
	if !ok {
		return
	}
	// Step from the theme the tile is drawn in, which is the configured default
	// when the host has none of its own.
	current := m.baseThemeForHost(host.Name).Name
	next := nextThemeName(current, delta)
	m.themePrefs.SetHostTheme(host.Name, next)
	if err := SaveThemePreferences(m.themePrefs); err != nil {
		m.quadStatus = "theme save failed: " + err.Error()
		return
	}
	m.quadStatus = fmt.Sprintf("%s theme: %s", host.Name, next)
}

// trackAlertOnsets records, per host, which sample each metric first went into
// alert on. A metric that recovers loses its entry, so re-tripping later counts
// as a fresh event; a metric that escalates (warn → crit) is re-stamped, since an
// escalation is news worth surfacing. De-escalation keeps the original onset.
func (m *Model) trackAlertOnsets(hostName string, info *internal.SystemInfo) {
	if m.alertOnsets == nil {
		m.alertOnsets = make(map[string]map[string]alertOnset)
	}
	if m.alertSamples == nil {
		m.alertSamples = make(map[string]int64)
	}

	m.alertSamples[hostName]++
	seq := m.alertSamples[hostName]

	onsets := m.alertOnsets[hostName]
	if onsets == nil {
		onsets = make(map[string]alertOnset)
		m.alertOnsets[hostName] = onsets
	}

	active := make(map[string]bool)
	for _, a := range hostAlerts(info, m.settings.Thresholds) {
		active[a.Metric] = true
		if prev, ok := onsets[a.Metric]; !ok || a.Sev > prev.sev {
			onsets[a.Metric] = alertOnset{seq: seq, sev: a.Sev}
		}
	}
	for metric := range onsets {
		if !active[metric] {
			delete(onsets, metric)
		}
	}
}

func (m *Model) appendMetricHistory(hostName string, info *internal.SystemInfo) {
	if m.metricHistories == nil {
		m.metricHistories = make(map[string]metricHistory)
	}
	history := m.metricHistories[hostName]
	history.CPU = appendClampedSample(history.CPU, info.CPU.UsagePercent)
	history.RAM = appendClampedSample(history.RAM, info.RAM.UsagePercent)

	if len(info.GPUs) > 0 {
		var utilTotal, vramUsed, vramTotal int
		for _, gpu := range info.GPUs {
			utilTotal += gpu.Utilization
			vramUsed += gpu.VRAMUsed
			vramTotal += gpu.VRAMTotal
		}
		history.GPU = appendClampedSample(history.GPU, float64(utilTotal)/float64(len(info.GPUs)))
		if vramTotal > 0 {
			history.VRAM = appendClampedSample(history.VRAM, (float64(vramUsed)/float64(vramTotal))*100)
		}
	}

	// Track temperature: max across all sensors (includes CPU + GPU from merge)
	var maxTemp float64
	for _, t := range info.Temps {
		if t.Celsius > maxTemp {
			maxTemp = t.Celsius
		}
	}
	for _, gpu := range info.GPUs {
		if float64(gpu.Temperature) > maxTemp {
			maxTemp = float64(gpu.Temperature)
		}
	}
	history.Temp = appendClampedSample(history.Temp, maxTemp)

	// Track network: total throughput normalized to 0-100 (ceiling ~125 MB/s ≈ 1 Gbps)
	var totalRate, rxRate, txRate float64
	for _, iface := range info.Network {
		totalRate += float64(iface.RXBps + iface.TXBps)
		rxRate += float64(iface.RXBps)
		txRate += float64(iface.TXBps)
	}
	// Raw rates per direction feed the mirrored graph, which scales itself.
	history.NetRX = appendClampedSample(history.NetRX, rxRate)
	history.NetTX = appendClampedSample(history.NetTX, txRate)
	networkPercent := 0.0
	if totalRate > 0 {
		maxRate := 125.0 * 1024 * 1024 // 125 MB/s
		pct := totalRate / maxRate * 100
		if pct > 100 {
			pct = 100
		}
		networkPercent = pct
	}
	history.Network = appendClampedSample(history.Network, networkPercent)

	// Per-fan RPM history for the single-host fan trend bars.
	if len(info.Fans) > 0 {
		if history.Fans == nil {
			history.Fans = make(map[string][]float64, len(info.Fans))
		}
		for _, fan := range info.Fans {
			history.Fans[fan.Name] = appendClampedSample(history.Fans[fan.Name], float64(fan.RPM))
		}
	}

	m.metricHistories[hostName] = history
}

func appendClampedSample(samples []float64, sample float64) []float64 {
	samples = append(samples, sample)
	if len(samples) > metricHistoryLimit {
		return samples[len(samples)-metricHistoryLimit:]
	}
	return samples
}

func rateNetworkInterfaces(previous []internal.NetworkInfo, current []internal.NetworkInfo, elapsedSeconds float64) []internal.NetworkInfo {
	if elapsedSeconds <= 0 {
		return current
	}
	previousByName := make(map[string]internal.NetworkInfo, len(previous))
	for _, iface := range previous {
		previousByName[iface.Name] = iface
	}
	rated := make([]internal.NetworkInfo, len(current))
	for i, iface := range current {
		rated[i] = iface
		prev, ok := previousByName[iface.Name]
		if !ok || iface.RXBytes < prev.RXBytes || iface.TXBytes < prev.TXBytes {
			continue
		}
		rated[i].RXBps = uint64(float64(iface.RXBytes-prev.RXBytes) / elapsedSeconds)
		rated[i].TXBps = uint64(float64(iface.TXBytes-prev.TXBytes) / elapsedSeconds)
	}
	return rated
}

func rateDiskIO(previous []internal.DiskIOInfo, current []internal.DiskIOInfo, elapsedSeconds float64) []internal.DiskIOInfo {
	if elapsedSeconds <= 0 {
		return current
	}
	previousByDevice := make(map[string]internal.DiskIOInfo, len(previous))
	for _, dev := range previous {
		previousByDevice[dev.Device] = dev
	}
	rated := make([]internal.DiskIOInfo, len(current))
	for i, dev := range current {
		rated[i] = dev
		prev, ok := previousByDevice[dev.Device]
		if !ok || dev.ReadBytes < prev.ReadBytes || dev.WriteBytes < prev.WriteBytes {
			continue
		}
		rated[i].ReadBps = uint64(float64(dev.ReadBytes-prev.ReadBytes) / elapsedSeconds)
		rated[i].WriteBps = uint64(float64(dev.WriteBytes-prev.WriteBytes) / elapsedSeconds)
	}
	return rated
}

// recordInsights feeds the trend store, derives throttling and forecast findings
// for the host, and logs whatever changed since the last poll.
func (m *Model) recordInsights(hostName string, info *internal.SystemInfo, now time.Time) {
	if m.trends == nil {
		m.trends = make(map[string]*trendStore)
	}
	ts := m.trends[hostName]
	if ts == nil {
		ts = newTrendStore()
		m.trends[hostName] = ts
	}
	ts.record(info, now)
	insights := computeInsights(ts, info, now)

	history := m.metricHistories[hostName]
	history.Insights = insights
	m.metricHistories[hostName] = history

	m.recordEvents(hostName, info, insights, now)
}

// rateGPUProcesses fills in per-process GPU utilization for drivers that expose
// only cumulative busy time (amdgpu fdinfo), from the change since the last poll,
// then orders the list busiest first. Drivers that report utilization directly
// are left as they are. A process seen for the first time stays at -1 (unknown)
// rather than showing a made-up zero.
func rateGPUProcesses(previous, current []internal.GPUProcessInfo, elapsedSeconds float64) []internal.GPUProcessInfo {
	type key struct {
		pid int
		gpu string
	}
	prev := make(map[key]internal.GPUProcessInfo, len(previous))
	for _, p := range previous {
		prev[key{p.PID, p.GPU}] = p
	}
	rated := make([]internal.GPUProcessInfo, len(current))
	copy(rated, current)
	for i, p := range rated {
		if p.UtilPct >= 0 || p.EngineNs == 0 || elapsedSeconds <= 0 {
			continue
		}
		before, ok := prev[key{p.PID, p.GPU}]
		if !ok || p.EngineNs < before.EngineNs {
			continue
		}
		pct := float64(p.EngineNs-before.EngineNs) / (elapsedSeconds * 1e9) * 100
		rated[i].UtilPct = math.Min(pct, 100)
	}
	sort.SliceStable(rated, func(i, j int) bool {
		if rated[i].UtilPct != rated[j].UtilPct {
			return rated[i].UtilPct > rated[j].UtilPct
		}
		return rated[i].VRAMMB > rated[j].VRAMMB
	})
	return rated
}

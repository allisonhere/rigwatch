package ui

import (
	"fmt"
	"strings"

	"github.com/allisonhere/rigwatch/internal"
)

// updateNotice is the header notice for an available update, or "".
func (m Model) updateNotice() string {
	if !m.updateInfo.Available {
		return ""
	}
	currentVer := m.updateInfo.CurrentVersion
	if !strings.HasPrefix(currentVer, "v") {
		currentVer = "v" + currentVer
	}
	return fmt.Sprintf("↑ Update available! %s → %s", currentVer, m.updateInfo.LatestVersion)
}

func (m Model) View() string {
	// Keep the render helpers' thresholds in sync with the live settings so
	// runtime changes (settings screen) take effect immediately, and publish the
	// animation frame so panels can pulse without threading it through every
	// render signature.
	activeThresholds = m.settings.Thresholds
	activeFrame = m.animationFrame

	// The style, toast and notice are published for this frame only.
	previousStyle := activeStyle
	activeStyle = StyleByName(m.settings.Style)
	if m.styleToast != "" && m.animationFrame < m.styleToastUntil {
		activeToast = m.styleToast
	}
	// The update notice rides in the header. It used to be appended below the
	// frame, which made a full-height screen two rows too tall, and the terminal
	// keeps the tail of an over-tall frame: the header scrolled away.
	activeNotice = m.updateNotice()
	activeGraphRows = graphRowsFor(m.height)
	previousLoad := activeLoad
	activeLoad = m.fleetLoad()
	defer func() {
		activeStyle = previousStyle
		activeToast, activeNotice = "", ""
		activeGraphRows = 0
		activeLoad = previousLoad
	}()

	// Everything outside a host tile draws in the default theme; tiles switch to
	// their own inside it.
	return renderWithTheme(m.chromeTheme(), m.renderScreen)
}

// fleetLoad is the mean CPU load of the selected hosts that are reporting, as
// 0..1. With nothing reporting yet it sits at the middle.
func (m Model) fleetLoad() float64 {
	total, count := 0.0, 0
	for _, host := range m.selectedHosts {
		if info := m.sysInfos[host.Name]; info != nil {
			total += info.CPU.UsagePercent
			count++
		}
	}
	if count == 0 {
		return 0.5
	}
	return clamp01(total / float64(count) / 100)
}

// renderDialog puts a dialog panel under the screen header, so the connection
// manager and password prompts belong to the same screen as everything else.
func (m Model) renderDialog(crumb, panel string) string {
	hero := renderHeroHeader("RIGWATCH // "+crumb, heroInfo{Stats: []string{"v" + internal.ShortVersion()}}, m.width, m.animationFrame)
	return clampToHeight(hero+"\n\n"+panel, m.height)
}

func (m Model) renderScreen() string {
	if m.helpVisible {
		return m.renderHelp()
	}

	if m.modeMenuOpen {
		return m.renderModeMenu()
	}

	switch m.screen {
	case ScreenHostList:
		switch m.manageMode {
		case manageForm:
			return m.renderDialog("HOSTS", m.renderHostForm())
		case manageConfirmDelete:
			return m.renderDialog("HOSTS", m.renderDeleteConfirm())
		case manageHostKeyConfirm:
			return m.renderDialog("HOSTS", m.renderHostKeyConfirm())
		case managePassword:
			return m.renderDialog("HOSTS", m.renderPasswordPrompt())
		case manageBusy:
			return m.renderDialog("HOSTS", m.renderManageBusy())
		case manageResult:
			return m.renderDialog("HOSTS", m.renderManageResult())
		}
		return m.renderHostList()

	case ScreenConnecting:
		return m.renderConnectingProgress()

	case ScreenDashboard:
		if len(m.selectedHosts) > 0 && m.currentHostIdx < len(m.selectedHosts) {
			currentHost := m.selectedHosts[m.currentHostIdx]

			if m.clients[currentHost.Name] == nil || m.sysInfos[currentHost.Name] == nil {
				return m.renderConnectingProgress()
			}

			hostIndicator := ""
			if len(m.selectedHosts) > 1 {
				hostIndicator = fmt.Sprintf(" [%d/%d]", m.currentHostIdx+1, len(m.selectedHosts))
			}
			return m.renderSingleHostTile(currentHost, hostIndicator)
		}
		return m.renderConnectingProgress()

	case ScreenOverview:
		return m.renderOverview()

	case ScreenQuad:
		return m.renderQuad()

	case ScreenSettings:
		return m.renderSettingsScreen()

	case ScreenTimeline:
		return m.renderTimeline()

	case ScreenPasswordPrompt:
		return m.renderDialog("CONNECT", m.renderConnectPasswordPrompt())
	}

	return ""
}

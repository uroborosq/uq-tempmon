package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"uq-tempmon/internal/monitor"
)

var (
	normalStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	warningStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	criticalStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	headerStyle   = lipgloss.NewStyle().Foreground(lipgloss.Color("6")).Bold(true)
	controlsStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("4"))
	selectedStyle = lipgloss.NewStyle().Reverse(true)
)

func fit(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if utf8.RuneCountInString(text) <= width {
		return text + strings.Repeat(" ", width-utf8.RuneCountInString(text))
	}
	runes := []rune(text)
	if width == 1 {
		return "…"
	}
	return string(runes[:width-1]) + "…"
}

func rowStyle(status monitor.Status) lipgloss.Style {
	switch status {
	case monitor.Warning:
		return warningStyle
	case monitor.Critical:
		return criticalStyle
	case monitor.Error:
		return errorStyle
	default:
		return normalStyle
	}
}

func panelColor(group sensorGroup) lipgloss.Color {
	status := monitor.Normal
	for _, row := range group.rows {
		switch row.Status {
		case monitor.Critical:
			return lipgloss.Color("1")
		case monitor.Error:
			status = monitor.Error
		case monitor.Warning:
			if status == monitor.Normal {
				status = monitor.Warning
			}
		}
	}
	switch status {
	case monitor.Error:
		return lipgloss.Color("8")
	case monitor.Warning:
		return lipgloss.Color("3")
	}
	palette := []lipgloss.Color{"2", "4", "5", "6", "12", "13", "14"}
	hash := 0
	for _, r := range group.adapter {
		hash = (hash*31 + int(r)) % len(palette)
	}
	return palette[hash]
}

func panelTop(adapter string, width int) string {
	if width < 2 {
		return fit("┌", width)
	}
	title := " " + adapter + " "
	if utf8.RuneCountInString(title) > width-2 {
		title = fit(title, width-2)
	}
	return "┌" + title + strings.Repeat("─", width-2-utf8.RuneCountInString(title)) + "┐"
}

func panelBottom(width int) string {
	if width < 2 {
		return fit("└", width)
	}
	return "└" + strings.Repeat("─", width-2) + "┘"
}

func panelContent(content string, width int, style lipgloss.Style) string {
	if width < 2 {
		return fit("│", width)
	}
	return "│" + style.Render(fit(content, width-2)) + "│"
}

func singlePanelLines(group sensorGroup, selected string, width int) []string {
	mode := 0
	if width < 100 {
		mode = 1
	}
	if width < 58 {
		mode = 2
	}
	labelWidth := width - 37
	if labelWidth > 24 {
		labelWidth = 24
	}
	var header string
	switch mode {
	case 0:
		header = fmt.Sprintf("  %-24s %9s %9s %9s %-9s", "sensor", "temp", "warn", "crit", "state")
	case 1:
		header = fmt.Sprintf("  %-*s %9s %9s %9s", labelWidth, "sensor", "temp", "warn", "crit")
	default:
		header = fmt.Sprintf("  %-24s %9s", "sensor", "temp")
	}

	panelStyle := lipgloss.NewStyle().Foreground(panelColor(group)).Bold(true)
	lines := []string{
		panelStyle.Render(panelTop(group.adapter, width)),
		panelContent(header, width, panelStyle),
	}
	for _, row := range group.rows {
		prefix := "  "
		if row.ID == selected {
			prefix = "> "
		}
		temperature := fmt.Sprintf("%8.1f°C", row.Temperature)
		if row.Status == monitor.Error {
			temperature = "      ERR"
		}
		var line string
		switch mode {
		case 0:
			line = fmt.Sprintf("%s%-24s %s %8.1f°C %8.1f°C %-9s", prefix, fit(row.Label, 24), temperature, row.WarningThreshold, row.CriticalThreshold, row.Status)
		case 1:
			line = fmt.Sprintf("%s%-*s %s %8.1f°C %8.1f°C", prefix, labelWidth, fit(row.Label, labelWidth), temperature, row.WarningThreshold, row.CriticalThreshold)
		default:
			line = fmt.Sprintf("%s%-24s %s", prefix, fit(row.Label, 24), temperature)
		}
		style := rowStyle(row.Status)
		if row.ID == selected {
			style = style.Inherit(selectedStyle)
		}
		lines = append(lines, panelContent(line, width, style))
	}
	return append(lines, panelStyle.Render(panelBottom(width)))
}

func panelLines(rows []monitor.Row, selected string, width int) []string {
	groups := sensorGroups(rows)
	columns, panelWidth := panelGridLayout(width, len(groups))
	var lines []string
	for start := 0; start < len(groups); start += columns {
		end := start + columns
		if end > len(groups) {
			end = len(groups)
		}
		panels := make([][]string, 0, end-start)
		height := 0
		for _, group := range groups[start:end] {
			panel := singlePanelLines(group, selected, panelWidth)
			panels = append(panels, panel)
			if len(panel) > height {
				height = len(panel)
			}
		}
		for line := 0; line < height; line++ {
			var row strings.Builder
			for i, panel := range panels {
				if i > 0 {
					row.WriteString(strings.Repeat(" ", panelGap))
				}
				if line < len(panel) {
					row.WriteString(panel[line])
				} else {
					row.WriteString(strings.Repeat(" ", panelWidth))
				}
			}
			lines = append(lines, row.String())
		}
	}
	return lines
}

func renderTable(rows []monitor.Row, selected string, offset, width, height int) string {
	if len(rows) == 0 {
		return "no temperature sensors found"
	}
	lines := panelLines(rows, selected, width)
	if offset < 0 {
		offset = 0
	}
	if offset > len(lines) {
		offset = len(lines)
	}
	end := offset + height
	if end > len(lines) {
		end = len(lines)
	}
	return strings.Join(lines[offset:end], "\n")
}

func (m Model) View() string {
	width := m.width
	if width <= 0 {
		width = 80
	}
	summary := monitor.Summarize(m.rows)
	last := "never"
	if !m.lastSuccess.IsZero() {
		last = m.lastSuccess.Format("15:04:05")
	}
	header := fmt.Sprintf("uq-tempmon | last: %s | normal %d warning %d critical %d error %d", last, summary.Normal, summary.Warning, summary.Critical, summary.Errors)
	if summary.HasHottest {
		header += fmt.Sprintf(" | hottest: %s %.1f°C", summary.HottestName, summary.HottestTemperature)
	}
	controls := fmt.Sprintf("sort: %s | filter: %s | / search  s sort  ↑/↓ select  q quit", m.sortMode, m.search.Value())
	sections := []string{headerStyle.Render(fit(header, width)), controlsStyle.Render(fit(controls, width))}
	if m.pollErr != nil {
		sections = append(sections, errorStyle.Render(fit("poll error: "+m.pollErr.Error(), width)))
	}
	sections = append(sections, renderTable(m.visible, m.selected, m.offset, width, m.tableHeight()))
	if m.height >= 12 && m.selected != "" {
		samples := m.history.Samples(m.selected, m.lastSuccess)
		min, max, ok := graphBounds(samples)
		current := "ERR"
		status := monitor.Error
		for _, row := range m.rows {
			if row.ID == m.selected {
				status = row.Status
				if row.Status != monitor.Error {
					current = fmt.Sprintf("%.1f°C", row.Temperature)
				}
			}
		}
		stats := "current " + current + " | no valid samples"
		if ok {
			stats = fmt.Sprintf("current %s | min %.1f°C | max %.1f°C", current, min, max)
		}
		sections = append(sections,
			headerStyle.Render(fit("history (5m) | "+stats, width)),
			rowStyle(status).Render(renderGraph(samples, width)),
		)
	}
	return strings.Join(sections, "\n")
}

package tui

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/lipgloss"
	"uq-tempmon/internal/monitor"
)

var (
	warningStyle  = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	criticalStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Bold(true)
	errorStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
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
		return lipgloss.NewStyle()
	}
}

func renderTable(rows []monitor.Row, selected string, offset, width, height int) string {
	if len(rows) == 0 {
		return "no temperature sensors found"
	}
	mode := 0
	if width < 100 {
		mode = 1
	}
	if width < 60 {
		mode = 2
	}
	var header string
	switch mode {
	case 0:
		header = fmt.Sprintf("  %-20s %-20s %9s %9s %9s %-9s", "adapter", "sensor", "temp", "warn", "crit", "state")
	case 1:
		header = fmt.Sprintf("  %-24s %-24s %9s %-9s", "adapter", "sensor", "temp", "state")
	default:
		header = fmt.Sprintf("  %-22s %-22s %9s", "adapter", "sensor", "temp")
	}
	lines := []string{fit(header, width)}
	end := offset + height
	if end > len(rows) {
		end = len(rows)
	}
	for _, row := range rows[offset:end] {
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
			line = fmt.Sprintf("%s%-20s %-20s %s %8.1f°C %8.1f°C %-9s", prefix, fit(row.Adapter, 20), fit(row.Label, 20), temperature, row.WarningThreshold, row.CriticalThreshold, row.Status)
		case 1:
			line = fmt.Sprintf("%s%-24s %-24s %s %-9s", prefix, fit(row.Adapter, 24), fit(row.Label, 24), temperature, row.Status)
		default:
			line = fmt.Sprintf("%s%-22s %-22s %s", prefix, fit(row.Adapter, 22), fit(row.Label, 22), temperature)
		}
		style := rowStyle(row.Status)
		if row.ID == selected {
			style = style.Inherit(selectedStyle)
		}
		lines = append(lines, style.Render(fit(line, width)))
	}
	return strings.Join(lines, "\n")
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
	sections := []string{fit(header, width), fit(controls, width)}
	if m.pollErr != nil {
		sections = append(sections, errorStyle.Render(fit("poll error: "+m.pollErr.Error(), width)))
	}
	sections = append(sections, renderTable(m.visible, m.selected, m.offset, width, m.tableHeight()))
	if m.height >= 12 && m.selected != "" {
		samples := m.history.Samples(m.selected, m.lastSuccess)
		min, max, ok := graphBounds(samples)
		current := "ERR"
		for _, row := range m.rows {
			if row.ID == m.selected && row.Status != monitor.Error {
				current = fmt.Sprintf("%.1f°C", row.Temperature)
			}
		}
		stats := "current " + current + " | no valid samples"
		if ok {
			stats = fmt.Sprintf("current %s | min %.1f°C | max %.1f°C", current, min, max)
		}
		sections = append(sections, fit("history (5m) | "+stats, width), renderGraph(samples, width))
	}
	return strings.Join(sections, "\n")
}
